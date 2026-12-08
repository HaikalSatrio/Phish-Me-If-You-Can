package webui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func TestSampleDeepSearchReplaysPreparedResultsOffline(t *testing.T) {
	s := newTestServer(t)
	s.options.Factory = func() (collector.Collector, error) {
		t.Error("the sample Deep Search started a collector")
		return nil, nil
	}
	review := func(decisions map[string]string) string {
		t.Helper()
		var body struct {
			Decisions []domain.CandidateDecision `json:"decisions"`
			Reason    string                     `json:"reason"`
		}
		for _, id := range []string{"demo-root", "demo-instagram", "demo-github"} {
			body.Decisions = append(body.Decisions, domain.CandidateDecision{CandidateID: id, Decision: decisions[id]})
		}
		body.Reason = "Sample review for the offline demo."
		w := request(s, "POST", "/api/cases/demo/review", body, true)
		var v View
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &v) != nil || !v.Demo {
			t.Fatalf("review: %d", w.Code)
		}
		return v.ID
	}
	deepen := func(id string, seeds ...string) (int, Job) {
		t.Helper()
		w := request(s, "POST", "/api/cases/"+id+"/deepen", deepenRequest{CandidateIDs: seeds, Authorized: true, Authorization: "own-account"}, true)
		var job Job
		json.Unmarshal(w.Body.Bytes(), &job)
		return w.Code, job
	}

	parent := review(map[string]string{"demo-root": "CONFIRM", "demo-instagram": "CONFIRM", "demo-github": "CONFIRM"})
	if w := request(s, "POST", "/api/cases/"+parent+"/deepen", deepenRequest{CandidateIDs: []string{"demo-github"}}, true); w.Code != 422 {
		t.Fatalf("unauthorized sample Deep Search: %d", w.Code)
	}
	code, job := deepen(parent, "demo-root", "demo-instagram", "demo-github")
	if code != 202 || job.Status != "complete" || job.Merge == nil || job.Merge.NewEvidence != 1 || job.Merge.NewCandidates != 0 {
		t.Fatalf("replay job: %d %+v", code, job)
	}
	if w := request(s, "GET", "/api/jobs/"+job.ID, nil, false); w.Code != 200 || !strings.Contains(w.Body.String(), `"complete"`) {
		t.Fatalf("job status: %d %s", w.Code, w.Body.String())
	}
	audit, err := os.ReadFile(filepath.Join(s.options.DataDir, job.ID+".audit.json"))
	if err != nil || !strings.Contains(string(audit), "no URL was fetched") || !strings.Contains(string(audit), `"parent": "`+parent+`"`) {
		t.Fatalf("audit: %s %v", audit, err)
	}

	w := request(s, "GET", "/api/cases/"+job.CaseID, nil, false)
	var v View
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("merged case: %d %s", w.Code, w.Body.String())
	}
	if !v.Demo {
		t.Fatal("the merged sample is no longer marked as a demo, so a later Deep Search could reach the network")
	}
	email := false
	for _, e := range v.Snapshot.Evidence {
		email = email || e.CandidateID == "demo-github" && e.Value == "mira.personal@example.org" && e.Sources[0].Rule == "github-commit-email-v1"
	}
	if !email {
		t.Fatal("commit email not merged into the sample GitHub account")
	}
	where := ""
	for _, f := range v.Briefing.Findings {
		if f.Kind == "email" {
			where = f.Where
		}
	}
	if !strings.Contains(where, "public GitHub commits") {
		t.Errorf("email finding does not name the commits: %q", where)
	}
	step := false
	for _, st := range v.Briefing.Steps {
		step = step || strings.Contains(st.Text, "Git commits") && len(st.Places) > 0 && strings.Contains(st.Places[0].URL, "/commit/")
	}
	if !step {
		t.Errorf("no commit fix in the sample briefing: %+v", v.Briefing.Steps)
	}

	// A sample GitHub account that was not saved gets nothing from the replay.
	other := review(map[string]string{"demo-root": "REJECT", "demo-instagram": "CONFIRM", "demo-github": "REJECT"})
	if code, job := deepen(other, "demo-instagram"); code != 202 || job.Merge == nil || job.Merge.NewEvidence != 0 {
		t.Fatalf("replay for unrelated seed: %d %+v", code, job)
	}
	if code, _ := deepen(other, "demo-github"); code != 422 {
		t.Fatalf("rejected seed replayed: %d", code)
	}
}
