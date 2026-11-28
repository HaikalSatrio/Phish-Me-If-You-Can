package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

type testCollector struct{ started chan struct{} }

func (c *testCollector) Collect(ctx context.Context, q collector.Query) collector.Result {
	close(c.started)
	<-ctx.Done()
	return collector.Result{Status: "CANCELLED", Incomplete: true}
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{Root: root, DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	s.config.SearXNGURL = ""
	t.Cleanup(s.Close)
	return s
}

func request(s *Server, method, path string, body any, token bool) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	if token {
		r.Header.Set("X-PMIYC-Token", s.token)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestLocalBoundaryAndAuthorization(t *testing.T) {
	if _, err := New(Options{Address: "0.0.0.0:8787"}); err == nil {
		t.Fatal("accepted public binding")
	}
	s := newTestServer(t)
	s.options.Factory = func() (collector.Collector, error) { t.Error("unauthorized collection"); return nil, nil }
	for _, tc := range []struct{ host, origin string }{{"attacker.example:8787", ""}, {"127.0.0.1:8787", "https://attacker.example"}, {"127.0.0.1:9999", ""}} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/bootstrap", nil)
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("boundary allowed %+v: %d", tc, w.Code)
		}
	}
	if w := request(s, "POST", "/api/search", map[string]string{"query": "Mira Example"}, false); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := request(s, "POST", "/api/search", map[string]string{"query": "Mira Example"}, true); w.Code != 422 {
		t.Fatal(w.Code)
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:8787/api/import", bytes.NewBufferString("{}"))
	r.Header.Set("X-PMIYC-Token", s.token)
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 415 {
		t.Fatal(w.Code)
	}
	w = request(s, "GET", "/", nil, false)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("id=\"query\"")) || w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("landing page or CSP missing")
	}
}

func TestDemoReviewAndImportPreserveOriginal(t *testing.T) {
	s := newTestServer(t)
	w := request(s, "GET", "/api/cases/demo", nil, false)
	var original View
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &original) != nil || !original.Demo || len(original.Cards) != 3 || original.Report.PES != nil {
		t.Fatalf("invalid demo: %s", w.Body.String())
	}
	choices := []domain.CandidateDecision{}
	for i, card := range original.Cards {
		decision := "PENDING"
		if i == 0 {
			decision = "CONFIRM"
		}
		choices = append(choices, domain.CandidateDecision{CandidateID: card.CandidateID, Decision: decision})
	}
	w = request(s, "POST", "/api/cases/demo/review", map[string]any{"decisions": choices, "reason": "Synthetic fixture review only"}, true)
	var reviewed View
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &reviewed) != nil || reviewed.ID == "demo" || reviewed.Cards[0].Decision != "CONFIRM" {
		t.Fatalf("review: %s", w.Body.String())
	}
	unchanged, err := s.read("demo")
	if err != nil || unchanged.Candidates[0].Decision != "PENDING" {
		t.Fatal("original was mutated")
	}
	audit, err := os.ReadFile(filepath.Join(s.options.DataDir, reviewed.ID+".audit.json"))
	if err != nil || !bytes.Contains(audit, []byte(`"parent": "demo"`)) {
		t.Fatalf("audit: %s, %v", audit, err)
	}
	w = request(s, "POST", "/api/import", original.Snapshot, true)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	w = request(s, "GET", "/api/cases/"+reviewed.ID+"/download", nil, false)
	var exported domain.Case
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &exported) != nil || exported.Candidates[0].Decision != "CONFIRM" || w.Header().Get("Content-Disposition") == "" {
		t.Fatal("export failed")
	}
	if w = request(s, "POST", "/api/import", map[string]string{"unknown": "value"}, true); w.Code != 400 {
		t.Fatal("unknown input accepted")
	}
}

func TestAsyncSearchRecoveryAndCancel(t *testing.T) {
	s := newTestServer(t)
	fake := &testCollector{started: make(chan struct{})}
	s.options.Factory = func() (collector.Collector, error) { return fake, nil }
	input := searchRequest{Query: "Mira Example", Authorized: true, Authorization: "own-account"}
	w := request(s, "POST", "/api/search", input, true)
	var job Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
		t.Fatal(w.Body.String())
	}
	select {
	case <-fake.started:
	case <-time.After(3 * time.Second):
		t.Fatal("collector not started")
	}
	if _, err := os.Stat(filepath.Join(s.options.DataDir, job.ID+".audit.json")); err != nil {
		t.Fatal("collection began without audit")
	}
	if w = request(s, "POST", "/api/search", input, true); w.Code != 409 {
		t.Fatal("concurrent search accepted")
	}
	w = request(s, "GET", "/api/bootstrap", nil, false)
	var boot struct {
		ActiveJob *Job `json:"active_job"`
	}
	if json.Unmarshal(w.Body.Bytes(), &boot) != nil || boot.ActiveJob == nil || boot.ActiveJob.ID != job.ID {
		t.Fatal("active search not recoverable")
	}
	if w = request(s, "POST", "/api/jobs/"+job.ID+"/cancel", struct{}{}, true); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		w = request(s, "GET", "/api/jobs/"+job.ID, nil, false)
		if err := json.Unmarshal(w.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		if job.Status == "cancelled" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("cancel did not finish")
}

func TestSingleBarInputClassification(t *testing.T) {
	for _, tc := range []struct{ query, platform, kind string }{{"Mira Example", "", "name"}, {"mira@example.org", "", "email"}, {"github:mira-demo", "", "account"}, {"@mira-demo", "github", "account"}, {"https://example.org/about", "", "url"}} {
		in, err := parseQuery(tc.query, tc.platform)
		if err != nil {
			t.Fatal(err)
		}
		if tc.kind == "name" && in.Name == "" || tc.kind == "email" && in.Email == "" || tc.kind == "url" && in.URL == "" || tc.kind == "account" && len(in.Accounts) != 1 {
			t.Fatalf("wrong classification: %+v", in)
		}
	}
	for _, raw := range []string{"", "@missing-platform", "https://user:password@example.org", "Mira\nExample"} {
		if _, err := parseQuery(raw, ""); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
