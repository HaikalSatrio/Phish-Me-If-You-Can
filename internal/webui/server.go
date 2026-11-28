package webui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/dossier"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/graph"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/search"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

type Options struct {
	Root    string
	Address string
	DataDir string
	Factory func() (collector.Collector, error)
}

type Server struct {
	options Options
	config  search.Config
	policy  domain.Policy
	token   string
	mu      sync.Mutex
	jobs    map[string]*Job
	cancels map[string]context.CancelFunc
	active  chan struct{}
}

type Job struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	StartedAt string `json:"started_at"`
	CaseID    string `json:"case_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

type View struct {
	ID             string                `json:"id"`
	Demo           bool                  `json:"demo"`
	Title          string                `json:"title"`
	Snapshot       domain.Case           `json:"snapshot"`
	Cards          []identity.ReviewCard `json:"cards"`
	Questions      []identity.Question   `json:"questions"`
	Report         domain.Report         `json:"report"`
	Graph          graph.Graph           `json:"graph"`
	ConfirmedGraph graph.Graph           `json:"confirmed_graph"`
	Profile        dossier.Report        `json:"profile"`
}

type Audit struct {
	Action        string         `json:"action"`
	At            string         `json:"at"`
	Parent        string         `json:"parent,omitempty"`
	Scope         string         `json:"scope,omitempty"`
	Authorization string         `json:"authorization,omitempty"`
	Rules         string         `json:"rules,omitempty"`
	Request       *searchRequest `json:"request,omitempty"`
}

var caseID = regexp.MustCompile(`^[a-f0-9]{24}$`)

func New(options Options) (*Server, error) {
	if options.Address == "" {
		options.Address = "127.0.0.1:8787"
	}
	host, port, err := net.SplitHostPort(options.Address)
	portNumber, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || portNumber < 1 || portNumber > 65535 || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("UI address must use a loopback IP, for example 127.0.0.1:8787")
	}
	if options.Root == "" {
		options.Root = "."
	}
	options.Root, err = filepath.Abs(options.Root)
	if err != nil {
		return nil, err
	}
	if options.DataDir == "" {
		options.DataDir = filepath.Join(options.Root, "data", "ui")
	}
	if err := os.MkdirAll(options.DataDir, 0700); err != nil {
		return nil, err
	}
	s := &Server{options: options, jobs: map[string]*Job{}, cancels: map[string]context.CancelFunc{}, active: make(chan struct{}, 1)}
	if err := storage.Read(filepath.Join(options.Root, "configs", "collector-default-v2.json"), &s.config); err != nil {
		return nil, err
	}
	if err := s.config.Validate(); err != nil {
		return nil, err
	}
	if err := storage.Read(filepath.Join(options.Root, "configs", "experimental-v1.json"), &s.policy); err != nil {
		return nil, err
	}
	if err := scoring.Validate(s.policy); err != nil {
		return nil, err
	}
	s.token, err = randomID(32)
	if err != nil {
		return nil, err
	}
	if s.options.Factory == nil {
		s.options.Factory = func() (collector.Collector, error) {
			client, err := collector.NewConfiguredDiscoveryWithOptions(time.Duration(s.config.TimeoutSeconds)*time.Second, s.config.SearXNGURL, s.config.SearXNGPreferences())
			if err == nil {
				client.SetInstagramOptions(time.Duration(s.config.TimeoutSeconds)*time.Second, s.config.Instagram)
			}
			return client, err
		}
	}
	return s, nil
}

func randomID(size int) (string, error) {
	b := make([]byte, size)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]any{"service": "pmiyc-ui", "version": "1"})
	})
	mux.HandleFunc("GET /api/bootstrap", s.bootstrap)
	mux.HandleFunc("GET /api/cases", s.list)
	mux.HandleFunc("GET /api/cases/{id}", s.get)
	mux.HandleFunc("GET /api/cases/{id}/download", s.download)
	mux.HandleFunc("POST /api/cases/{id}/review", s.review)
	mux.HandleFunc("POST /api/import", s.importCase)
	mux.HandleFunc("POST /api/search", s.startSearch)
	mux.HandleFunc("GET /api/jobs/{id}", s.job)
	mux.HandleFunc("POST /api/jobs/{id}/cancel", s.cancel)
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(s.options.Root, "web"))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'")
		host, port, err := net.SplitHostPort(r.Host)
		_, expectedPort, _ := net.SplitHostPort(s.options.Address)
		ip := net.ParseIP(host)
		if err != nil || port != expectedPort || host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			problem(w, 403, "Host lokal tidak valid.")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			problem(w, 403, "Permintaan harus berasal dari UI lokal ini.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if r.Header.Get("X-PMIYC-Token") != s.token {
				problem(w, 403, "Sesi lokal berubah. Muat ulang halaman.")
				return
			}
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || media != "application/json" {
				problem(w, 415, "Gunakan application/json.")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected exactly one JSON document")
	}
	return nil
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	ready := false
	u, err := url.Parse(s.config.SearXNGURL)
	if err == nil && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1") {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(u.String(), "/")+"/healthz", nil)
		client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		if response, err := client.Do(req); err == nil {
			ready = response.StatusCode == 200
			response.Body.Close()
		}
	}
	var activeJob *Job
	s.mu.Lock()
	for _, job := range s.jobs {
		if job.Status == "running" {
			copy := *job
			activeJob = &copy
			break
		}
	}
	s.mu.Unlock()
	reply(w, 200, map[string]any{"token": s.token, "search_ready": ready, "request_budget": s.config.RequestBudget, "timeout_seconds": s.config.SessionTimeoutSeconds, "demo_id": "demo", "active_job": activeJob})
}

func (s *Server) read(id string) (domain.Case, error) {
	var c domain.Case
	path := filepath.Join(s.options.DataDir, id+".json")
	if id == "demo" {
		path = filepath.Join(s.options.Root, "fixtures", "linked-accounts-demo.json")
	} else if !caseID.MatchString(id) {
		return c, fmt.Errorf("invalid case id")
	}
	if err := storage.Read(path, &c); err != nil {
		return c, err
	}
	return evidence.Normalize(c)
}

func (s *Server) view(id string, c domain.Case) (View, error) {
	r, err := scoring.Calculate(c, s.policy)
	if err != nil {
		return View{}, err
	}
	p, err := dossier.Build(c)
	if err != nil {
		return View{}, err
	}
	demo := id == "demo" || c.Search != nil && strings.Contains(c.Search.Scope, "Authored synthetic review fixture")
	return View{ID: id, Demo: demo, Title: c.Target.Name, Snapshot: c, Cards: identity.Cards(c), Questions: identity.NextQuestions(c), Report: r, Profile: p, Graph: graph.Build(c, graph.Options{Policy: s.policy, IncludeUnconfirmed: true}), ConfirmedGraph: graph.Build(c, graph.Options{Policy: s.policy})}, nil
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	c, err := s.read(r.PathValue("id"))
	if err != nil {
		problem(w, 404, "Snapshot tidak ditemukan atau tidak valid.")
		return
	}
	v, err := s.view(r.PathValue("id"), c)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	reply(w, 200, v)
}

func (s *Server) save(id string, c domain.Case, audit Audit) error {
	if !caseID.MatchString(id) {
		return fmt.Errorf("invalid case id")
	}
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".audit.json"), audit); err != nil {
		return err
	}
	return storage.WriteNew(filepath.Join(s.options.DataDir, id+".json"), c)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	type entry struct {
		ID         string `json:"id"`
		Title      string `json:"title"`
		Status     string `json:"status"`
		UpdatedAt  string `json:"updated_at"`
		Candidates int    `json:"candidates"`
	}
	entries := []entry{}
	warnings := 0
	files, err := os.ReadDir(s.options.DataDir)
	if err != nil {
		problem(w, 500, "Riwayat tidak dapat dibaca.")
		return
	}
	for _, file := range files {
		id := strings.TrimSuffix(file.Name(), ".json")
		if !caseID.MatchString(id) || file.IsDir() {
			continue
		}
		c, err := s.read(id)
		if err != nil {
			warnings++
			continue
		}
		status, at := "IMPORTED", ""
		if c.Search != nil {
			status, at = c.Search.Status, c.Search.UpdatedAt
		}
		if info, err := file.Info(); err == nil && at == "" {
			at = info.ModTime().UTC().Format(time.RFC3339)
		}
		entries = append(entries, entry{ID: id, Title: c.Target.Name, Status: status, UpdatedAt: at, Candidates: len(c.Candidates)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].UpdatedAt > entries[j].UpdatedAt })
	reply(w, 200, map[string]any{"cases": entries, "warnings": warnings})
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	c, err := s.read(r.PathValue("id"))
	if err != nil {
		problem(w, 404, "Snapshot tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="pmiyc-case-`+r.PathValue("id")+`.json"`)
	reply(w, 200, c)
}

func (s *Server) review(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Decisions []domain.CandidateDecision `json:"decisions"`
		Reason    string                     `json:"reason"`
	}
	if err := decode(w, r, &input, 1<<20); err != nil {
		problem(w, 400, err.Error())
		return
	}
	if len(input.Reason) > 2000 {
		problem(w, 400, "Alasan review terlalu panjang.")
		return
	}
	c, err := s.read(r.PathValue("id"))
	if err != nil {
		problem(w, 404, "Snapshot tidak ditemukan.")
		return
	}
	c, err = identity.Review(c, input.Decisions, input.Reason, time.Now())
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	id, err := randomID(12)
	if err != nil {
		problem(w, 500, "ID snapshot tidak dapat dibuat.")
		return
	}
	if err = s.save(id, c, Audit{Action: "review", At: time.Now().UTC().Format(time.RFC3339), Parent: r.PathValue("id")}); err != nil {
		problem(w, 500, err.Error())
		return
	}
	v, err := s.view(id, c)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	reply(w, 201, v)
}

func (s *Server) importCase(w http.ResponseWriter, r *http.Request) {
	var c domain.Case
	if err := decode(w, r, &c, 16<<20); err != nil {
		problem(w, 400, err.Error())
		return
	}
	c, err := evidence.Normalize(c)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	id, err := randomID(12)
	if err != nil {
		problem(w, 500, "ID snapshot tidak dapat dibuat.")
		return
	}
	if err = s.save(id, c, Audit{Action: "import", At: time.Now().UTC().Format(time.RFC3339)}); err != nil {
		problem(w, 500, err.Error())
		return
	}
	v, err := s.view(id, c)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	reply(w, 201, v)
}

type searchRequest struct {
	Query            string               `json:"query"`
	Platform         string               `json:"platform,omitempty"`
	Company          string               `json:"company,omitempty"`
	Location         string               `json:"location,omitempty"`
	Organizations    []string             `json:"organizations,omitempty"`
	Accounts         []domain.AccountClue `json:"accounts,omitempty"`
	DiscoverAccounts bool                 `json:"discover_accounts"`
	Authorized       bool                 `json:"authorized"`
	Authorization    string               `json:"authorization"`
}

func parseQuery(raw, platform string) (search.Input, error) {
	raw = strings.TrimSpace(raw)
	in := search.Input{Provider: "web"}
	if raw == "" || len(raw) > 4096 {
		return in, fmt.Errorf("Masukkan nama, email, username, atau URL profil.")
	}
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User != nil {
			return in, fmt.Errorf("URL profil tidak valid.")
		}
		in.URL = raw
		return in, nil
	}
	if strings.Contains(raw, "@") && !strings.HasPrefix(raw, "@") && !strings.Contains(raw, ":") {
		email, err := domain.NormalizeEmailClue(raw)
		in.Email = email
		return in, err
	}
	if p, handle, ok := strings.Cut(raw, ":"); ok {
		accounts, err := collector.NormalizeAccounts([]domain.AccountClue{{Platform: p, Username: handle}})
		in.Accounts = accounts
		return in, err
	}
	if strings.HasPrefix(raw, "@") {
		if platform == "" {
			return in, fmt.Errorf("Pilih platform untuk username ini.")
		}
		accounts, err := collector.NormalizeAccounts([]domain.AccountClue{{Platform: platform, Username: raw}})
		in.Accounts = accounts
		return in, err
	}
	if len(raw) > 150 || strings.ContainsAny(raw, "\r\n") {
		return in, fmt.Errorf("Nama harus berisi paling banyak 150 byte dalam satu baris.")
	}
	in.Name = raw
	return in, nil
}

func (s *Server) startSearch(w http.ResponseWriter, r *http.Request) {
	var input searchRequest
	if err := decode(w, r, &input, 1<<20); err != nil {
		problem(w, 400, err.Error())
		return
	}
	if !input.Authorized || input.Authorization != "own-account" && input.Authorization != "written-permission" {
		problem(w, 422, "Konfirmasikan cakupan dan dasar izin sebelum menelusuri sumber publik.")
		return
	}
	in, err := parseQuery(input.Query, input.Platform)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	in.Company, in.Location, in.DiscoverAccounts = input.Company, input.Location, input.DiscoverAccounts
	in.Organizations, err = domain.NormalizeOrganizations(input.Organizations)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	in.Accounts, err = collector.NormalizeAccounts(append(in.Accounts, input.Accounts...))
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	if len(input.Company) > 150 || len(input.Location) > 150 {
		problem(w, 422, "Petunjuk kantor/lokasi terlalu panjang.")
		return
	}
	select {
	case s.active <- struct{}{}:
	default:
		problem(w, 409, "Satu pencarian masih berjalan. Tunggu atau batalkan terlebih dahulu.")
		return
	}
	id, err := randomID(12)
	if err != nil {
		<-s.active
		problem(w, 500, "ID pencarian tidak dapat dibuat.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &Job{ID: id, Status: "running", StartedAt: time.Now().UTC().Format(time.RFC3339)}
	audit := Audit{Action: "search", At: job.StartedAt, Scope: strings.TrimSpace(input.Query), Authorization: input.Authorization, Request: &input, Rules: fmt.Sprintf("Read-only public sources; budget=%d requests; deadline=%ds; linked accounts=%t; no login/CAPTCHA bypass", s.config.RequestBudget, s.config.SessionTimeoutSeconds, input.DiscoverAccounts)}
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".audit.json"), audit); err != nil {
		cancel()
		<-s.active
		problem(w, 500, err.Error())
		return
	}
	s.mu.Lock()
	s.jobs[id] = job
	s.cancels[id] = cancel
	s.mu.Unlock()
	reply(w, 202, *job)
	go func() {
		defer func() { cancel(); <-s.active }()
		client, err := s.options.Factory()
		if err == nil && client == nil {
			err = fmt.Errorf("collector is unavailable")
		}
		var c domain.Case
		if err == nil {
			c, err = search.Run(ctx, client, in, s.config, nil)
		}
		if err == nil {
			err = storage.WriteNew(filepath.Join(s.options.DataDir, id+".json"), c)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.cancels, id)
		if err != nil {
			job.Status, job.Error = "error", err.Error()
		} else {
			job.Status, job.CaseID = "complete", id
		}
		if ctx.Err() != nil {
			job.Status = "cancelled"
		}
	}()
}

func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, cancel := range s.cancels {
		cancel()
	}
}

func (s *Server) job(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[r.PathValue("id")]
	if !ok {
		problem(w, 404, "Pencarian tidak ditemukan.")
		return
	}
	reply(w, 200, *job)
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel, ok := s.cancels[r.PathValue("id")]; ok {
		cancel()
		reply(w, 200, map[string]string{"status": "cancelling"})
		return
	}
	problem(w, 404, "Tidak ada pencarian aktif untuk dibatalkan.")
}
