package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

type collectorFunc func(context.Context, collector.Query) collector.Result

func (f collectorFunc) Collect(ctx context.Context, q collector.Query) collector.Result {
	return f(ctx, q)
}

func startFlowJob(t *testing.T, s *Server, input searchRequest) Job {
	t.Helper()
	w := request(s, "POST", "/api/search", input, true)
	var job Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
		t.Fatalf("start: %d %s", w.Code, w.Body.String())
	}
	return job
}

func awaitFlowJob(t *testing.T, s *Server, id string) Job {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		w := request(s, "GET", "/api/jobs/"+id, nil, false)
		var job Job
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
			t.Fatalf("job: %s", w.Body.String())
		}
		if job.Status != "running" {
			return job
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return Job{}
}

func reopenFlowServer(t *testing.T, previous *Server) *Server {
	t.Helper()
	previous.Close()
	s, err := New(previous.options)
	if err != nil {
		t.Fatal(err)
	}
	s.config.SearXNGURL = ""
	t.Cleanup(s.Close)
	return s
}

func TestSearchValidatesContextBeforeCreatingJobAndForwardsSite(t *testing.T) {
	s := newTestServer(t)
	queries := make(chan collector.Query, 1)
	s.options.Factory = func() (collector.Collector, error) { return &queryCollector{queries: queries}, nil }
	input := searchRequest{Query: "Mira Example", Authorized: true, Authorization: "own-account"}
	for _, invalid := range []searchRequest{
		{Query: "Mira\x00Example", Authorized: true, Authorization: input.Authorization},
		{Query: input.Query, Authorized: true, Authorization: input.Authorization, Site: "https://orbit.example/team"},
		{Query: input.Query, Authorized: true, Authorization: input.Authorization, Company: "Orbit\nLabs"},
		{Query: input.Query, Authorized: true, Authorization: input.Authorization, Location: "City\x01"},
	} {
		if w := request(s, "POST", "/api/search", invalid, true); w.Code != 422 {
			t.Fatalf("invalid input accepted: %s", w.Body.String())
		}
	}
	files, err := os.ReadDir(s.options.DataDir)
	if err != nil || len(files) != 0 {
		t.Fatal("invalid input created audit/job files", err)
	}
	input.Company, input.Location, input.Site = "  Orbit\t Labs  ", "  Test   City ", " Orbit.Example "
	job := startFlowJob(t, s, input)
	select {
	case q := <-queries:
		if q.Site != "orbit.example" || q.Company != "Orbit Labs" || q.Location != "Test City" {
			t.Fatalf("clues dropped: %+v", q)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("collector not reached")
	}
	awaitFlowJob(t, s, job.ID)
	var audit Audit
	if err := storage.Read(filepath.Join(s.options.DataDir, job.ID+".audit.json"), &audit); err != nil {
		t.Fatal(err)
	}
	if audit.Request.Site != "orbit.example" || audit.Request.Company != "Orbit Labs" {
		t.Fatalf("audit differs from effective input: %+v", audit.Request)
	}
}

func TestFinishedAndFailedJobsSurviveServerRestart(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			s := newTestServer(t)
			s.options.Factory = func() (collector.Collector, error) {
				if fail {
					return nil, fmt.Errorf("synthetic collector initialization failed")
				}
				return collectorFunc(func(context.Context, collector.Query) collector.Result { return collector.Result{Status: "EMPTY"} }), nil
			}
			job := startFlowJob(t, s, searchRequest{Query: "Mira Example", Authorized: true, Authorization: "own-account"})
			before := awaitFlowJob(t, s, job.ID)
			if fail && before.Status != "error" || !fail && before.Status != "complete" {
				t.Fatalf("unexpected terminal job: %+v", before)
			}
			reopened := reopenFlowServer(t, s)
			after := awaitFlowJob(t, reopened, job.ID)
			if before.Status != after.Status || before.CaseID != after.CaseID || before.Error != after.Error {
				t.Fatalf("restart changed state: before=%+v after=%+v", before, after)
			}
		})
	}
}

func TestLegacyInterruptedAndCorruptJobRecovery(t *testing.T) {
	s := newTestServer(t)
	interrupted, legacy, corrupt, imported := "aaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccc", "dddddddddddddddddddddddd"
	c, err := s.read("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, interrupted+".audit.json"), Audit{Action: "search", At: "2026-11-29T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{legacy, corrupt} {
		if err := s.save(id, c, Audit{Action: "search"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(s.options.DataDir, corrupt+".job.json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.save(imported, c, Audit{Action: "import"}); err != nil {
		t.Fatal(err)
	}
	s = reopenFlowServer(t, s)
	if job := awaitFlowJob(t, s, interrupted); job.Status != "interrupted" || job.CaseID != "" || job.Error == "" {
		t.Fatalf("uncompleted search presented as finished: %+v", job)
	}
	for _, id := range []string{legacy, corrupt} {
		job := awaitFlowJob(t, s, id)
		if job.Status != "complete" || job.CaseID != id || job.Note == "" {
			t.Fatalf("legacy snapshot not recovered: %+v", job)
		}
	}
	if w := request(s, "GET", "/api/jobs/"+imported, nil, false); w.Code != 404 {
		t.Fatal("import exposed as a search")
	}
	if w := request(s, "GET", "/api/jobs/not-a-job", nil, false); w.Code != 404 {
		t.Fatal("invalid job ID accepted")
	}
}

func TestRecoveredJobDoesNotAdvertiseMissingSnapshot(t *testing.T) {
	s := newTestServer(t)
	id := "eeeeeeeeeeeeeeeeeeeeeeee"
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".audit.json"), Audit{Action: "search"}); err != nil {
		t.Fatal(err)
	}
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, id+".job.json"), Job{ID: id, Status: "complete", CaseID: id}); err != nil {
		t.Fatal(err)
	}
	job := awaitFlowJob(t, reopenFlowServer(t, s), id)
	if job.Status != "error" || job.CaseID != "" || job.Error == "" {
		t.Fatalf("unavailable snapshot advertised as a usable result: %+v", job)
	}
}

func TestCloseWaitsForCancelledResultAndRejectsNewJobs(t *testing.T) {
	s := newTestServer(t)
	started, cancelled, release, closed := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	s.options.Factory = func() (collector.Collector, error) {
		return collectorFunc(func(ctx context.Context, _ collector.Query) collector.Result {
			close(started)
			<-ctx.Done()
			close(cancelled)
			<-release
			return collector.Result{Status: "CANCELLED", Incomplete: true}
		}), nil
	}
	job := startFlowJob(t, s, searchRequest{Query: "Mira Example", Authorized: true, Authorization: "own-account"})
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("not started")
	}
	go func() { s.Close(); close(closed) }()
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("not cancelled")
	}
	select {
	case <-closed:
		t.Fatal("Close returned before its worker finished")
	default:
	}
	if w := request(s, "POST", "/api/search", searchRequest{Query: "Mira Example", Authorized: true, Authorization: "own-account"}, true); w.Code != 503 {
		t.Fatalf("search accepted during shutdown: %d", w.Code)
	}
	unblock()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not drain worker")
	}
	s = reopenFlowServer(t, s)
	if job := awaitFlowJob(t, s, job.ID); job.Status != "cancelled" {
		t.Fatalf("cancelled job lost after restart: %+v", job)
	}
}

func TestSyntheticSearchToReviewAndHTMLReport(t *testing.T) {
	s := newTestServer(t)
	s.options.Factory = func() (collector.Collector, error) {
		return collectorFunc(func(context.Context, collector.Query) collector.Result {
			return collector.Result{Status: "SUCCESS", Requests: 1, Events: []collector.Event{{Operation: "fixture:public-page", Status: "SUCCESS"}}, Profiles: []collector.Profile{{Key: "mira-example", Platform: "web", Name: "Mira Example", URL: "https://mira.example/", SourceURL: "https://mira.example/", Email: "mira@example.org", Facts: []collector.Fact{{Type: "page_text", Value: "Mira Example works as Engineer at Orbit Labs."}}}}}
		}), nil
	}
	job := startFlowJob(t, s, searchRequest{Query: "Mira Example", Authorized: true, Authorization: "own-account"})
	job = awaitFlowJob(t, s, job.ID)
	if job.Status != "complete" || job.CaseID == "" {
		t.Fatalf("synthetic collection failed: %+v", job)
	}
	var unreviewed View
	w := request(s, "GET", "/api/cases/"+job.CaseID, nil, false)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &unreviewed) != nil {
		t.Fatal(w.Body.String())
	}
	if len(unreviewed.Cards) != 1 || unreviewed.Report.PES != nil || len(unreviewed.Cards[0].Claims) == 0 {
		t.Fatalf("unexpected initial review state: %+v", unreviewed.Cards)
	}
	claim := reviewClaim(t, s, unreviewed.ID, unreviewed.Cards[0].Claims[0].RelationID, "ACCEPT")
	if claim.Report.PES != nil {
		t.Fatal("claim acceptance bypassed identity review")
	}
	w = request(s, "POST", "/api/cases/"+claim.ID+"/review", map[string]any{"reason": "Synthetic subject confirmation only", "decisions": []domain.CandidateDecision{{CandidateID: claim.Cards[0].CandidateID, Decision: "CONFIRM"}}}, true)
	var confirmed View
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &confirmed) != nil || confirmed.Report.PES == nil {
		t.Fatalf("identity/scoring flow: HTTP=%d report=%+v", w.Code, confirmed.Report)
	}
	w = request(s, "GET", "/api/cases/"+confirmed.ID+"/report", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Mira Example") || !strings.Contains(w.Body.String(), "their own") {
		t.Fatal("report lost subject or original search authorization")
	}
	original, err := s.read(unreviewed.ID)
	if err != nil || original.Candidates[0].Decision != "PENDING" {
		t.Fatal("review mutated original search result", err)
	}
}
