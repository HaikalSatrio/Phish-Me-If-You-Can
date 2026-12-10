package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/graph"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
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
	if w.Code != 404 {
		t.Fatal("removed JSON export route is still available")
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

type queryCollector struct{ queries chan collector.Query }

func (c *queryCollector) Collect(_ context.Context, q collector.Query) collector.Result {
	c.queries <- q
	return collector.Result{Status: "EMPTY"}
}

func TestDeeperSearchStartsFromConfirmedCandidateOnly(t *testing.T) {
	s := newTestServer(t)
	fake := &queryCollector{queries: make(chan collector.Query, 1)}
	s.options.Factory = func() (collector.Collector, error) { return fake, nil }
	ask := func(id, candidate string) *httptest.ResponseRecorder {
		return request(s, "POST", "/api/cases/"+id+"/deepen", deepenRequest{CandidateID: candidate, Authorized: true, Authorization: "written-permission"}, true)
	}
	if w := ask("demo", "demo-instagram"); w.Code != 422 {
		t.Fatalf("sample data seeded a search: %d %s", w.Code, w.Body.String())
	}
	c, err := s.read("demo")
	if err != nil {
		t.Fatal(err)
	}
	c.Search.Scope = "Public web observations only."
	c.Candidates[1].Decision = "CONFIRM"
	parent := "0123456789abcdef01234567"
	if err := s.save(parent, c, Audit{Action: "import"}); err != nil {
		t.Fatal(err)
	}
	if w := request(s, "POST", "/api/cases/"+parent+"/deepen", deepenRequest{CandidateID: "demo-instagram"}, true); w.Code != 422 {
		t.Fatalf("unauthorized deeper search accepted: %d", w.Code)
	}
	if w := ask(parent, "demo-github"); w.Code != 422 {
		t.Fatalf("unconfirmed candidate seeded a search: %d", w.Code)
	}
	if w := ask(parent, "missing"); w.Code != 404 {
		t.Fatalf("unknown candidate: %d", w.Code)
	}
	long := strings.Repeat("x", 151)
	if w := request(s, "POST", "/api/cases/"+parent+"/deepen", deepenRequest{CandidateID: "demo-instagram", Authorized: true, Authorization: "own-account", Company: &long}, true); w.Code != 422 {
		t.Fatalf("long company clue accepted: %d", w.Code)
	}
	badSite := "https://orbit.example/team"
	if w := request(s, "POST", "/api/cases/"+parent+"/deepen", deepenRequest{CandidateID: "demo-instagram", Authorized: true, Authorization: "own-account", Site: &badSite}, true); w.Code != 422 {
		t.Fatalf("site with scheme and path accepted: %d", w.Code)
	}
	company, location, unit, site := "  Orbit   Labs ", "", " Platform  Team", "Orbit.Example"
	w := request(s, "POST", "/api/cases/"+parent+"/deepen", deepenRequest{CandidateID: "demo-instagram", Authorized: true, Authorization: "written-permission", Company: &company, Location: &location, Unit: &unit, Site: &site}, true)
	var job Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
		t.Fatal(w.Body.String())
	}
	var q collector.Query
	select {
	case q = <-fake.queries:
	case <-time.After(3 * time.Second):
		t.Fatal("collector not started")
	}
	if q.URL != "https://www.instagram.com/pmiyc_demo_mira_7421" || q.Name != "Mira Example" || q.Company != "Orbit Labs" || q.Location != "" || !q.DiscoverAccounts || len(q.Accounts) != 1 || q.Accounts[0].Platform != "instagram" || len(q.Organizations) != 2 || q.Organizations[1] != "Platform Team" || !q.Focused || q.Site != "orbit.example" {
		t.Fatalf("wrong deeper query: %+v", q)
	}
	audit, err := os.ReadFile(filepath.Join(s.options.DataDir, job.ID+".audit.json"))
	if err != nil || !bytes.Contains(audit, []byte(`"action": "deepen"`)) || !bytes.Contains(audit, []byte(`"parent": "`+parent+`"`)) {
		t.Fatalf("audit: %s, %v", audit, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for job.Status != "complete" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		json.Unmarshal(request(s, "GET", "/api/jobs/"+job.ID, nil, false).Body.Bytes(), &job)
	}
	result, err := s.read(job.CaseID)
	if job.Status != "complete" || err != nil || result.Target.Name != "Mira Example" || job.Merge == nil || len(result.Candidates) != 3 || result.Candidates[1].Decision != "CONFIRM" {
		t.Fatalf("deeper search result: %+v %v", job, err)
	}
	unchanged, err := s.read(parent)
	if err != nil || unchanged.Candidates[1].Decision != "CONFIRM" {
		t.Fatal("parent snapshot changed")
	}
}

func TestDeeperResultsMergeIntoParentAndKeepDecisions(t *testing.T) {
	s := newTestServer(t)
	parent, err := s.read("demo")
	if err != nil {
		t.Fatal(err)
	}
	parent.Search.Scope = "Public web observations only."
	decisions := []domain.CandidateDecision{}
	for _, c := range parent.Candidates {
		d := "PENDING"
		if c.ID == "demo-root" || c.ID == "demo-instagram" {
			d = "CONFIRM"
		}
		decisions = append(decisions, domain.CandidateDecision{CandidateID: c.ID, Decision: d})
	}
	parent, err = identity.Review(parent, decisions, "Subject confirmed both accounts", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	source := domain.Source{Rule: "fixture-v1", ResponseSHA256: strings.Repeat("a", 64), URL: "https://mira.example/talks", ObservedAt: "2026-12-01T10:00:00Z", Collector: "web/test"}
	found := domain.Case{SchemaVersion: "1", Target: parent.Target, Search: &domain.SearchSession{ID: "search-deeper", Provider: "web", RequestsUsed: 5, Attempts: 1, Status: "REVIEW_REQUIRED", UpdatedAt: "2026-12-01T10:00:00Z", Events: []domain.SearchEvent{{Operation: "web:anchor", Status: "SUCCESS"}}},
		Candidates: []domain.Candidate{
			{ID: "demo-instagram", RequiresReview: true, ProfileURL: parent.Candidates[1].ProfileURL, Decision: "PENDING", Matches: []string{}, Contradictions: []string{}, Missing: []string{}},
			{ID: "web-talks", RequiresReview: true, ProfileURL: source.URL, Decision: "PENDING", Matches: []string{}, Contradictions: []string{}, Missing: []string{}},
		},
		Evidence: []domain.Evidence{
			{ID: "demo-instagram-page_description", CandidateID: "demo-instagram", Type: "page_description", Value: "Speaker at Orbit Labs meetup", Status: "OBSERVED", Confidence: 0.5, Discoverability: 0.5, Sources: []domain.Source{source}},
			{ID: "web-talks-page_title", CandidateID: "web-talks", Type: "page_title", Value: "Talks by Mira Example", Status: "OBSERVED", Confidence: 0.5, Discoverability: 0.5, Sources: []domain.Source{source}},
		},
		Coverage: []domain.Coverage{{Source: "web:anchor", Status: "SUCCESS"}},
	}
	original := domain.CollectionReceipt{URL: source.URL, Rule: source.Rule, ObservedAt: source.ObservedAt, Platform: "web", Status: "FAILED", Reason: "Unavailable"}
	parent.Receipts = []domain.CollectionReceipt{original}
	retry := original
	retry.Status, retry.ResponseSHA256, retry.Reason = "SUCCESS", source.ResponseSHA256, "Read page"
	unsupported := retry
	unsupported.URL += "/unobserved"
	found.Receipts = []domain.CollectionReceipt{retry, unsupported}
	parent.Coverage = []domain.Coverage{{Source: "web:anchor", Status: "FAILED"}, {Source: "previous", Status: "SUCCESS"}, {Source: "empty", Status: "EMPTY"}}
	found.Coverage = append(found.Coverage, domain.Coverage{Source: "previous", Status: "BLOCKED"}, domain.Coverage{Source: "empty", Status: "FAILED"}, domain.Coverage{Source: "new", Status: "EMPTY"})
	merged, summary, err := mergeDeeper(parent, found, "0123456789abcdef01234567", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Receipts) != 1 || merged.Receipts[0] != retry || parent.Receipts[0] != original {
		t.Fatalf("incorrect receipt recovery: %+v", merged.Receipts)
	}
	if len(merged.Coverage) != 4 || merged.Coverage[0].Status != "SUCCESS" || merged.Coverage[1].Status != "SUCCESS" || merged.Coverage[2].Status != "EMPTY" || merged.Coverage[3].Source != "new" || parent.Coverage[0].Status != "FAILED" {
		t.Fatalf("incorrect cumulative coverage: %+v, parent: %+v", merged.Coverage, parent.Coverage)
	}
	if summary.NewCandidates != 1 || summary.NewEvidence != 2 || len(merged.Candidates) != len(parent.Candidates)+1 {
		t.Fatalf("summary %+v, %d candidates", summary, len(merged.Candidates))
	}
	states := map[string]string{}
	for _, c := range merged.Candidates {
		states[c.ID] = c.Decision
	}
	if states["demo-root"] != "CONFIRM" || states["demo-instagram"] != "CONFIRM" || states["web-talks"] != "PENDING" {
		t.Fatalf("decisions not kept: %v", states)
	}
	if len(merged.IdentityReviews) != 2 || merged.Search.RequestsUsed != parent.Search.RequestsUsed+5 {
		t.Fatalf("review or session not recorded: %d reviews, %d requests", len(merged.IdentityReviews), merged.Search.RequestsUsed)
	}
	if len(parent.Candidates) != 3 || len(parent.IdentityReviews) != 1 || len(parent.IdentityReviews[0].Decisions) != 3 {
		t.Fatal("parent snapshot was changed")
	}
	g := graph.Build(merged, graph.Options{Policy: s.policy})
	for _, n := range g.Nodes {
		if n.Label == "Talks by Mira Example" {
			t.Fatal("unreviewed candidate appears in the confirmed graph")
		}
	}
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

func TestReportFollowsReviewBackToSearchAuthorization(t *testing.T) {
	s := newTestServer(t)
	c, err := s.read("demo")
	if err != nil {
		t.Fatal(err)
	}
	// Drop the synthetic marker so the snapshot reads like a real search.
	c.Search = nil
	search, reviewed := "aaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbb"
	if err := s.save(search, c, Audit{Action: "search", Scope: "Mira Example", Authorization: "own-account"}); err != nil {
		t.Fatal(err)
	}
	if err := s.save(reviewed, c, Audit{Action: "review", Parent: search}); err != nil {
		t.Fatal(err)
	}
	w := request(s, "GET", "/api/cases/"+reviewed+"/report", nil, false)
	body := w.Body.String()
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(body, "their own") || !strings.Contains(body, "Mira Example") {
		t.Fatalf("report: %d %s", w.Code, body)
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'self'") || strings.Contains(csp, "script-src") {
		t.Fatalf("report policy: %s", csp)
	}
	if w.Header().Get("Content-Disposition") != "" {
		t.Fatal("the report should open in the browser by default")
	}
	w = request(s, "GET", "/api/cases/"+reviewed+"/report?download=1", nil, false)
	if !strings.Contains(w.Header().Get("Content-Disposition"), "pmiyc-report-"+reviewed+".html") {
		t.Fatal("download should name the file")
	}
	w = request(s, "GET", "/api/cases/"+reviewed+"/report?embedded=1", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `class="embedded-report"`) {
		t.Fatal("inline report did not use the transparent workspace theme")
	}
	w = request(s, "GET", "/api/cases/"+reviewed+"/report?embedded=1&download=1", nil, false)
	if strings.Contains(w.Body.String(), `class="embedded-report"`) {
		t.Fatal("downloaded report should retain a standalone background")
	}
	if w = request(s, "GET", "/api/cases/demo/report", nil, false); w.Code != 200 || strings.Contains(w.Body.String(), "No authorization record") {
		t.Fatal("the demo report should not ask for an authorization record")
	}
}
