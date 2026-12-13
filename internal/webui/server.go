package webui

import (
	"bytes"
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
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/enrich"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/facts"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/graph"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/report"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scenario"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/search"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

type Options struct {
	Root    string
	Address string
	DataDir string
	Factory func() (collector.Collector, error)
	// Narrator, when enabled, adds local-model scenario narratives to the
	// HTML report. It is off unless a model is configured.
	Narrator scenario.Config
	// Curator, when enabled, is the model that reads collected pages and posts
	// for scenario material during a Deep Search. It is usually a smaller,
	// faster model than the narrator, which writes. When it is off, the
	// narrator's model does the curation too.
	Curator scenario.Config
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
	closing bool
	workers sync.WaitGroup
}

type Job struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	StartedAt string `json:"started_at"`
	CaseID    string `json:"case_id,omitempty"`
	Error     string `json:"error,omitempty"`
	// Merge is set when a deeper search was added to its parent snapshot.
	Merge *MergeSummary `json:"merge,omitempty"`
	Note  string        `json:"note,omitempty"`
	// Stage names the part of a long search that is running.
	Stage string `json:"stage,omitempty"`
}

type View struct {
	// Added names the candidate a POST to /accounts added or marked as the
	// subject's own.
	Added          string                `json:"added,omitempty"`
	ScoreHistory   string                `json:"score_history,omitempty"`
	ID             string                `json:"id"`
	Demo           bool                  `json:"demo"`
	Title          string                `json:"title"`
	Snapshot       domain.Case           `json:"snapshot"`
	Cards          []identity.ReviewCard `json:"cards"`
	Questions      []identity.Question   `json:"questions"`
	Report         domain.Report         `json:"report"`
	Briefing       report.Briefing       `json:"briefing"`
	Facts          []report.FactRow      `json:"facts"`
	Posts          *report.PostReading   `json:"posts,omitempty"`
	Graph          graph.Graph           `json:"graph"`
	ConfirmedGraph graph.Graph           `json:"confirmed_graph"`
	Profile        dossier.Report        `json:"profile"`
	// Relevance orders candidates for review; it is not an identity decision.
	Relevance   map[string]Relevance   `json:"relevance"`
	DeeperClues map[string]DeeperClues `json:"deeper_clues"`
}

type Audit struct {
	Note          string         `json:"note,omitempty"`
	Seeds         []string       `json:"seeds,omitempty"`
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
	if err := storage.Read(filepath.Join(options.Root, "configs", "collector-default-v3.json"), &s.config); err != nil {
		return nil, err
	}
	if err := s.config.Validate(); err != nil {
		return nil, err
	}
	if err := storage.Read(filepath.Join(options.Root, "configs", "pes-1.0-draft.json"), &s.policy); err != nil {
		return nil, err
	}
	if err := scoring.Validate(s.policy); err != nil {
		return nil, err
	}
	if options.Narrator.Enabled() {
		if err := options.Narrator.Validate(); err != nil {
			return nil, fmt.Errorf("report narrator: %w", err)
		}
	}
	if options.Curator.Enabled() {
		if err := options.Curator.Validate(); err != nil {
			return nil, fmt.Errorf("curation model: %w", err)
		}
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
	mux.HandleFunc("GET /api/cases/{id}/output", s.output)
	mux.HandleFunc("POST /api/cases/{id}/scenarios", s.output)
	mux.HandleFunc("POST /api/cases/{id}/narratives", s.narrate)
	mux.HandleFunc("GET /api/cases/{id}/report", s.exportReport)
	mux.HandleFunc("POST /api/cases/{id}/review", s.review)
	mux.HandleFunc("POST /api/cases/{id}/relations", s.reviewRelations)
	mux.HandleFunc("POST /api/cases/{id}/facts", s.reviewFacts)
	mux.HandleFunc("POST /api/cases/{id}/accounts", s.addAccounts)
	mux.HandleFunc("POST /api/cases/{id}/deepen", s.deepen)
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
			problem(w, 403, "Invalid local host.")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			problem(w, 403, "Requests must originate from this local UI.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if r.Header.Get("X-PMIYC-Token") != s.token {
				problem(w, 403, "The local session changed. Reload the page.")
				return
			}
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || media != "application/json" {
				problem(w, 415, "Use application/json.")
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
	threshold := 0.0
	if s.policy.Remediation != nil {
		threshold = s.policy.Remediation.ScenarioThreshold
	}
	brief := report.Brief(c, r, threshold)
	if narratives, err := s.savedNarratives(id); err == nil {
		for i, m := range brief.Messages {
			if n, ok := narratives[m.ID]; ok && m.Possible {
				copy := n
				brief.Messages[i].Narrative = &copy
			}
		}
	}
	return View{ScoreHistory: s.scoreHistory(id, r), ID: id, Demo: isDemo(id, c), Title: c.Target.Name, Snapshot: c, Cards: identity.Cards(c), Questions: identity.NextQuestions(c), Report: r, Briefing: brief, Facts: report.ReviewFacts(c, r), Posts: report.Posts(c), Profile: p, Graph: graph.Build(c, graph.Options{Policy: s.policy, IncludeUnconfirmed: true}), ConfirmedGraph: graph.Build(c, graph.Options{Policy: s.policy}), Relevance: relevance(c), DeeperClues: deeperClues(c)}, nil
}

func isDemo(id string, c domain.Case) bool {
	return id == "demo" || c.Search != nil && strings.Contains(c.Search.Scope, "Authored synthetic review fixture")
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id != "demo" && !caseID.MatchString(id) {
		problem(w, 404, "Snapshot not found.")
		return
	}
	c, err := s.read(id)
	if os.IsNotExist(err) {
		problem(w, 404, "Snapshot not found.")
		return
	}
	if err != nil {
		problem(w, 422, "Could not load the saved snapshot.")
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
	return s.writeScoredSnapshot(id, c, audit.Parent)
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
		problem(w, 500, "Could not read history.")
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

// reportInput gathers what the HTML report and the narrator both read: the
// snapshot, its score, whether scenarios were requested, and the narratives
// the local model already wrote for it.
func (s *Server) reportInput(w http.ResponseWriter, id string) (report.Input, bool) {
	c, err := s.read(id)
	if err != nil {
		problem(w, 404, "Snapshot not found or invalid.")
		return report.Input{}, false
	}
	scored, err := scoring.Calculate(c, s.policy)
	if err != nil {
		problem(w, 422, err.Error())
		return report.Input{}, false
	}
	saved, err := s.savedScenarios(id)
	if err != nil {
		problem(w, 500, "Could not read saved scenarios.")
		return report.Input{}, false
	}
	in := report.Input{ScoreHistory: s.scoreHistory(id, scored), OmitScenarios: saved == nil, ID: id, Demo: isDemo(id, c), Case: c, Report: scored, Policy: s.policy, GeneratedAt: time.Now()}
	if !in.Demo {
		in.Authorization = s.authorization(id)
	}
	if !in.OmitScenarios {
		if n, err := s.savedNarratives(id); err == nil && len(n) > 0 {
			in.Narratives, in.NarrativeModel = n, s.options.Narrator.Model
		}
	}
	return in, true
}

// exportReport renders the snapshot as a self-contained HTML report. It
// carries its own policy: inline styles only, no scripts or remote loads.
// It never calls the model: narratives written when scenarios were
// generated are read from disk, so the report opens at once.
func (s *Server) exportReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	in, ok := s.reportInput(w, id)
	if !ok {
		return
	}
	in.Embedded = r.URL.Query().Get("embedded") == "1" && r.URL.Query().Get("download") != "1"
	var b bytes.Buffer
	if err := report.Render(&b, in); err != nil {
		problem(w, 500, "Could not build the report.")
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; frame-ancestors 'self'; form-action 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="pmiyc-report-`+id+`.html"`)
	}
	_, _ = w.Write(b.Bytes())
}

// narrate asks the local model to write an example for each open scenario
// and saves what passed its checks next to the snapshot. It takes a minute or
// two, so the app calls it after the quick scenarios are already on screen.
func (s *Server) narrate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var input struct{}
	if err := decode(w, r, &input, 1024); err != nil {
		problem(w, 400, err.Error())
		return
	}
	if !s.options.Narrator.Enabled() {
		problem(w, 422, "No local model is set up, so examples cannot be written.")
		return
	}
	in, ok := s.reportInput(w, id)
	if !ok {
		return
	}
	if in.OmitScenarios {
		problem(w, 422, "Generate scenarios first.")
		return
	}
	in.Narratives = nil
	narratives, trace := scenario.Narrate(r.Context(), s.options.Narrator, in)
	// One line per run in the server's terminal, so a model that is down,
	// slow or unhelpful is visible. It carries counts, not facts.
	note := ""
	if trace.ErrorCode != "" {
		note = " · " + trace.ErrorCode
	}
	if trace.Note != "" {
		note += " · " + trace.Note
	}
	fmt.Printf("Report %s narratives: %s, %d written, %d dropped, %.1fs%s\n", id, trace.Status, trace.Generated, trace.Dropped, float64(trace.DurationMS)/1000, note)
	if len(narratives) > 0 {
		if err := s.saveNarratives(id, narratives); err != nil {
			problem(w, 500, "Could not save the examples.")
			return
		}
	}
	reply(w, 200, map[string]any{"narratives": narratives, "model": s.options.Narrator.Model, "status": trace.Status, "note": trace.Note, "written": len(narratives)})
}

var authorizationBasis = map[string]string{
	"own-account":        "The operator stated the accounts searched are their own.",
	"written-permission": "The operator stated they hold written permission from the person assessed.",
}

// authorization follows review and deepen parents back to the audit record
// that holds the operator's stated basis for the search.
func (s *Server) authorization(id string) *report.Authorization {
	for range 32 {
		if !caseID.MatchString(id) {
			return nil
		}
		var a Audit
		if err := storage.Read(filepath.Join(s.options.DataDir, id+".audit.json"), &a); err != nil {
			return nil
		}
		if a.Authorization != "" {
			basis := authorizationBasis[a.Authorization]
			if basis == "" {
				basis = a.Authorization
			}
			return &report.Authorization{Basis: basis, Scope: a.Scope, Rules: a.Rules, At: a.At}
		}
		id = a.Parent
	}
	return nil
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
		problem(w, 400, "Review reason is too long.")
		return
	}
	c, err := s.read(r.PathValue("id"))
	if err != nil {
		problem(w, 404, "Snapshot not found.")
		return
	}
	c, err = identity.Review(c, input.Decisions, input.Reason, time.Now())
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	id, err := randomID(12)
	if err != nil {
		problem(w, 500, "Could not create a snapshot ID.")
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

// reviewRelations saves operator decisions on extracted claims as a new
// snapshot. Like identity review, the parent snapshot is never modified.
func (s *Server) reviewRelations(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Decisions []enrich.RelationChoice `json:"decisions"`
		Reason    string                  `json:"reason"`
	}
	if err := decode(w, r, &input, 1<<20); err != nil {
		problem(w, 400, err.Error())
		return
	}
	c, err := s.read(r.PathValue("id"))
	if err != nil {
		problem(w, 404, "Snapshot not found.")
		return
	}
	c, changed, err := enrich.ReviewRelations(c, input.Decisions, input.Reason, time.Now())
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	id, err := randomID(12)
	if err != nil {
		problem(w, 500, "Could not create a snapshot ID.")
		return
	}
	if err = s.save(id, c, Audit{Action: "review-relations", At: time.Now().UTC().Format(time.RFC3339), Parent: r.PathValue("id"), Rules: fmt.Sprintf("%d claim decisions changed", changed)}); err != nil {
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

// reviewFacts saves the subject's answers about individual details (is this
// number theirs?) as a new snapshot; the parent snapshot is never modified.
func (s *Server) reviewFacts(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Decisions []facts.Choice `json:"decisions"`
		Reason    string         `json:"reason"`
	}
	if err := decode(w, r, &input, 1<<20); err != nil {
		problem(w, 400, err.Error())
		return
	}
	c, err := s.read(r.PathValue("id"))
	if err != nil {
		problem(w, 404, "Snapshot not found.")
		return
	}
	c, changed, err := facts.Review(c, input.Decisions, input.Reason, time.Now())
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	id, err := randomID(12)
	if err != nil {
		problem(w, 500, "Could not create a snapshot ID.")
		return
	}
	if err = s.save(id, c, Audit{Action: "review-facts", At: time.Now().UTC().Format(time.RFC3339), Parent: r.PathValue("id"), Rules: fmt.Sprintf("%d fact answers changed", changed)}); err != nil {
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
		problem(w, 500, "Could not create a snapshot ID.")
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
	Site             string               `json:"site,omitempty"`
	Authorized       bool                 `json:"authorized"`
	Authorization    string               `json:"authorization"`
}

func parseQuery(raw, platform string) (search.Input, error) {
	raw = strings.TrimSpace(raw)
	in := search.Input{Provider: "web"}
	if raw == "" || len(raw) > 4096 {
		return in, fmt.Errorf("Enter a name, email, username, or profile URL.")
	}
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User != nil {
			return in, fmt.Errorf("Invalid profile URL.")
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
			return in, fmt.Errorf("Select a platform for this username.")
		}
		accounts, err := collector.NormalizeAccounts([]domain.AccountClue{{Platform: platform, Username: raw}})
		in.Accounts = accounts
		return in, err
	}
	if len(raw) > 150 || strings.ContainsAny(raw, "\r\n") {
		return in, fmt.Errorf("Names must fit within 150 bytes on one line.")
	}
	name, err := normalizeContextClue(raw)
	in.Name = name
	return in, err
}

func (s *Server) startSearch(w http.ResponseWriter, r *http.Request) {
	var input searchRequest
	if err := decode(w, r, &input, 1<<20); err != nil {
		problem(w, 400, err.Error())
		return
	}
	if !authorized(input.Authorized, input.Authorization) {
		problem(w, 422, "Confirm scope and authorization before searching public sources.")
		return
	}
	in, err := parseQuery(input.Query, input.Platform)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	in.Company, err = normalizeContextClue(input.Company)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	in.Location, err = normalizeContextClue(input.Location)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	in.Site = strings.ToLower(strings.TrimSpace(input.Site))
	if in.Site != "" && !collector.ValidSite(in.Site) {
		problem(w, 422, "Site must be a domain such as example.ac.id, without https:// or a path.")
		return
	}
	in.DiscoverAccounts = input.DiscoverAccounts
	in.Organizations, err = domain.NormalizeOrganizations(input.Organizations)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	// A short keyword plus a company is the common consent-based case: the
	// operator knows the given name and employer, not the full name. Add the
	// company's public domain and fuller spelling as search hints so the first
	// pass can reach institutional pages and spellings the operator omitted.
	if in.Site == "" {
		if domains := collector.CompanySites(in.Company, 1); len(domains) > 0 {
			in.Site = domains[0]
		}
	}
	if aliases := collector.CompanyAliases(in.Company); len(aliases) > 0 {
		in.Organizations, err = domain.NormalizeOrganizations(mergeOrganizations(in.Organizations, aliases...))
		if err != nil {
			problem(w, 422, err.Error())
			return
		}
	}
	in.Accounts, err = collector.NormalizeAccounts(append(in.Accounts, input.Accounts...))
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	input.Company, input.Location, input.Site = in.Company, in.Location, in.Site
	s.launch(w, in, Audit{Action: "search", Scope: strings.TrimSpace(input.Query), Authorization: input.Authorization, Request: &input}, nil)
}

func authorized(confirmed bool, basis string) bool {
	return confirmed && (basis == "own-account" || basis == "written-permission")
}

type deepenRequest struct {
	OtherInformation string   `json:"other_information,omitempty"`
	CandidateIDs     []string `json:"candidate_ids,omitempty"`
	CandidateID      string   `json:"candidate_id"`
	Authorized       bool     `json:"authorized"`
	Authorization    string   `json:"authorization"`
	// Optional clues edited by the operator. A missing field keeps the clue
	// of the parent search; an empty string removes it.
	Name     *string `json:"name,omitempty"`
	Company  *string `json:"company,omitempty"`
	Location *string `json:"location,omitempty"`
	// Unit is a role, department, or program, such as "Cyber Security
	// Program". It becomes an extra organization clue.
	Unit *string `json:"unit,omitempty"`
	// Site limits one query to a domain, such as example.ac.id. A missing field
	// uses the confirmed page's own institution domain; "" turns it off.
	Site *string `json:"site,omitempty"`
}

// deepen starts a new public search seeded by a candidate the operator has
// already saved as belonging to the subject. The parent snapshot is not
// changed, and everything the new search finds starts as PENDING.
func (s *Server) deepen(w http.ResponseWriter, r *http.Request) {
	var input deepenRequest
	if err := decode(w, r, &input, 1<<16); err != nil {
		problem(w, 400, err.Error())
		return
	}
	if !authorized(input.Authorized, input.Authorization) {
		problem(w, 422, "Confirm scope and authorization before searching public sources.")
		return
	}
	parent := r.PathValue("id")
	c, err := s.read(parent)
	if err != nil {
		problem(w, 404, "Snapshot not found or invalid.")
		return
	}
	// The synthetic sample never reaches the network: its Deep Search replays
	// prepared results, so the demo works offline.
	if isDemo(parent, c) {
		s.replayDemoDeepSearch(w, input, c, parent)
		return
	}
	if input.CandidateID == "" || len(input.CandidateIDs) > 0 {
		s.deepenCollection(w, input, c, parent)
		return
	}
	var seed *domain.Candidate
	for i := range c.Candidates {
		if c.Candidates[i].ID == input.CandidateID {
			seed = &c.Candidates[i]
		}
	}
	if seed == nil {
		problem(w, 404, "Candidate not found in this snapshot.")
		return
	}
	if seed.Decision != "CONFIRM" {
		problem(w, 422, "Save this candidate as belonging to the subject before searching deeper.")
		return
	}
	in, err := deeperInput(c, *seed)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	for _, clue := range []struct {
		value  *string
		target *string
	}{{input.Name, &in.Name}, {input.Company, &in.Company}, {input.Location, &in.Location}} {
		if clue.value == nil {
			continue
		}
		v, err := normalizeContextClue(*clue.value)
		if err != nil {
			problem(w, 422, err.Error())
			return
		}
		*clue.target = v
	}
	unit := ""
	if input.Unit != nil {
		unit, err = normalizeContextClue(*input.Unit)
		if err != nil {
			problem(w, 422, err.Error())
			return
		}
		if unit != "" && !strings.EqualFold(unit, in.Company) {
			if in.Organizations, err = domain.NormalizeOrganizations(append(in.Organizations, unit)); err != nil {
				problem(w, 422, err.Error())
				return
			}
		}
	}
	if input.Site != nil {
		in.Site = strings.ToLower(strings.TrimSpace(*input.Site))
		if in.Site != "" && !collector.ValidSite(in.Site) {
			problem(w, 422, "Site must be a domain such as example.ac.id, without https:// or a path.")
			return
		}
	}
	request := searchRequest{Query: in.URL, Company: in.Company, Location: in.Location, Organizations: in.Organizations, Accounts: in.Accounts, DiscoverAccounts: true, Site: in.Site, Authorized: true, Authorization: input.Authorization}
	scope := fmt.Sprintf("Deeper search from confirmed candidate %s (%s)", seed.ID, in.URL)
	if in.Name != "" {
		scope += " for " + in.Name
	}
	if in.Company != "" {
		scope += " at " + in.Company
	}
	if unit != "" {
		scope += ", " + unit
	}
	if in.Site != "" {
		scope += " (site " + in.Site + ")"
	}
	audit := Audit{Action: "deepen", Parent: parent, Scope: scope, Authorization: input.Authorization, Request: &request}
	// A confirmed Instagram profile gets the long read of its posts, which
	// needs the larger budget and deadline of a seeded Deep Search. Every
	// confirmed seed is recorded, so the curation pass reads its pages too.
	audit.Seeds = []string{seed.ID}
	if accounts := instagramSeeds(c, []string{seed.ID}); len(accounts) > 0 {
		in.InstagramPosts, in.InstagramAfter = s.deepPosts(), accounts
	}
	if socialSeeds(c, []string{seed.ID}) > 0 {
		in.SocialPosts = s.deepPosts()
	}
	in.GitHubCommits = githubSeed(c, []string{seed.ID})
	s.launch(w, in, audit, &c)
}

// deepPosts is how many posts one Deep Search reads from a confirmed
// Instagram profile.
func (s *Server) deepPosts() int {
	options := collector.InstagramOptions{MaxPosts: 3}
	if s.config.Instagram != nil {
		options = *s.config.Instagram
	}
	return options.DeepPosts()
}

// deeperInput turns a confirmed candidate into the clues of a new search: its
// public page as the seed, its account handle when the URL names one, and the
// subject name and context clues of the parent search.
func deeperInput(c domain.Case, seed domain.Candidate) (search.Input, error) {
	in := search.Input{Provider: "web", DiscoverAccounts: true, Focused: true}
	u, err := url.Parse(seed.ProfileURL)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || len(seed.ProfileURL) > 4096 {
		return in, fmt.Errorf("This candidate has no usable public page URL.")
	}
	in.URL = seed.ProfileURL
	in.Site = collector.SiteScope(seed.ProfileURL)
	if platform, handle, ok := collector.AccountRoute(seed.ProfileURL); ok {
		if accounts, err := collector.NormalizeAccounts([]domain.AccountClue{{Platform: platform, Username: handle}}); err == nil {
			in.Accounts = accounts
		}
	}
	if c.Search != nil {
		in.Name, in.Company, in.Location = c.Search.Name, c.Search.Company, c.Search.Location
		in.Organizations = append([]string(nil), c.Search.Organizations...)
	}
	if name := candidateName(c, seed); name != "" {
		in.Name = name
	}
	// A fuller name read from the subject's own posts outranks a shorter
	// candidate display name, so a later Deep Search does not regress to the
	// short form the collection first started from.
	known := []string{c.Target.Name}
	if c.Search != nil && c.Search.Name != "" {
		known = append(known, c.Search.Name)
	}
	for _, name := range known {
		if in.Name != "" && completesName(name, in.Name) {
			in.Name = name
		}
	}
	// A confirmed candidate that did not state a fuller name itself still
	// shares the fuller name a confirmed sibling page stated for the subject.
	if seed.Decision == "CONFIRM" {
		if owner := knownOwnerName(c); owner != "" && (in.Name == "" || completesName(owner, in.Name)) {
			in.Name = owner
		}
	}
	if value, err := normalizeContextClue(seed.Company); err == nil && evidence.Informative(value) {
		in.Company = value
	}
	// A page may spell an abbreviated company out in full, and the company's
	// own domain is the most likely place to find its people. The site is a
	// search hint, not a filter; social candidates keep their own URL.
	if value, err := normalizeContextClue(seed.Location); err == nil && evidence.Informative(value) {
		in.Location = value
	}
	if in.Site == "" {
		if domains := collector.CompanySites(in.Company, 1); len(domains) > 0 {
			in.Site = domains[0]
		}
	}
	if in.Company != "" {
		in.Organizations = mergeOrganizations(in.Organizations, collector.CompanyAliases(in.Company)...)
	}
	if in.Name == "" && profile.DisplayName(c.Target.Name) {
		in.Name = c.Target.Name
	}
	// The role the candidate's page states lets the deeper search run both the
	// full name alone and the full name with the company and its role.
	in.Role = candidateRole(c, seed)
	return in, nil
}

// launch runs one collection job in the background after its audit record is
// written. Only one job runs at a time. With a parent snapshot, the results
// are merged into a copy of it.
func (s *Server) launch(w http.ResponseWriter, in search.Input, audit Audit, parent *domain.Case) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		problem(w, 503, "The server is shutting down. Start a new search after it restarts.")
		return
	}
	select {
	case s.active <- struct{}{}:
	default:
		problem(w, 409, "A search is already running. Wait or cancel it first.")
		return
	}
	id, err := randomID(12)
	if err != nil {
		<-s.active
		problem(w, 500, "Could not create a search ID.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	config := s.config
	if len(audit.Seeds) > 0 {
		config.RequestBudget = 100
		config.SessionTimeoutSeconds = 600
	}
	job := &Job{ID: id, Status: "running", StartedAt: time.Now().UTC().Format(time.RFC3339)}
	audit.At = job.StartedAt
	audit.Rules = fmt.Sprintf("Read-only public sources; budget=%d requests; deadline=%ds; linked accounts=%t; no login/CAPTCHA bypass", config.RequestBudget, config.SessionTimeoutSeconds, in.DiscoverAccounts)
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".audit.json"), audit); err != nil {
		cancel()
		<-s.active
		problem(w, 500, err.Error())
		return
	}
	s.jobs[id] = job
	s.cancels[id] = cancel
	s.workers.Add(1)
	reply(w, 202, *job)
	go func() {
		defer s.workers.Done()
		defer func() { cancel(); <-s.active }()
		var client collector.Collector
		err := ctx.Err()
		if err == nil {
			client, err = s.options.Factory()
		}
		if err == nil && client == nil {
			err = fmt.Errorf("collector is unavailable")
		}
		var c domain.Case
		if err == nil {
			if in.InstagramPosts > 0 || in.SocialPosts > 0 {
				s.setStage(job, "reading the social posts and searching public sources")
			}
			c, err = search.Run(ctx, client, in, config, nil)
		}
		found := c
		var merge *MergeSummary
		note := ""
		if err == nil && parent != nil {
			if merged, summary, mergeErr := mergeDeeper(*parent, c, audit.Parent, time.Now()); mergeErr == nil {
				c, merge = merged, &summary
			} else {
				note = mergeErr.Error() + ". The results were saved as a separate snapshot."
			}
		}
		if err == nil && merge != nil && (in.InstagramPosts > 0 || in.SocialPosts > 0) && ctx.Err() == nil {
			c, note = s.deepenFromPosts(ctx, client, job, in, config, audit, c, found, merge)
		}
		// Curate what the whole Deep Search collected, including the pages the
		// follow-up search just found, so the output and the scenario narrator
		// see the boss, close friend or plan read from any of them.
		if err == nil && len(audit.Seeds) > 0 && ctx.Err() == nil {
			s.curatePages(ctx, job, &c, audit.Seeds)
		}
		if err == nil {
			err = s.writeScoredSnapshot(id, c, audit.Parent)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.cancels, id)
		if err != nil {
			job.Status, job.Error = "error", err.Error()
		} else {
			job.Status, job.CaseID, job.Merge, job.Note = "complete", id, merge, note
		}
		if ctx.Err() != nil {
			job.Status = "cancelled"
		}
		if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".job.json"), job); err != nil {
			job.Note = strings.TrimSpace(job.Note + " Search status could not be persisted; check saved cases after restarting.")
		}
	}()
}

func (s *Server) Close() {
	s.mu.Lock()
	s.closing = true
	for _, cancel := range s.cancels {
		cancel()
	}
	s.mu.Unlock()
	s.workers.Wait()
}

func (s *Server) job(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	job, ok := s.jobs[r.PathValue("id")]
	if ok {
		copy := *job
		s.mu.Unlock()
		reply(w, 200, copy)
	} else {
		s.mu.Unlock()
		job, err := s.savedJob(r.PathValue("id"))
		if err != nil {
			problem(w, 404, "Search not found.")
			return
		}
		reply(w, 200, job)
	}
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel, ok := s.cancels[r.PathValue("id")]; ok {
		cancel()
		reply(w, 200, map[string]string{"status": "cancelling"})
		return
	}
	problem(w, 404, "No active search to cancel.")
}
