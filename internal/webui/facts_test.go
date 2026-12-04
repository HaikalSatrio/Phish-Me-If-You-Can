package webui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/report"
)

func factRow(v View, value string) report.FactRow {
	for _, f := range v.Facts {
		if domain.FactKey(f.Category, f.Value) == domain.FactKey(f.Category, value) {
			return f
		}
	}
	return report.FactRow{}
}

func answer(t *testing.T, s *Server, id, value, decision string) View {
	t.Helper()
	body := map[string]any{"decisions": []map[string]string{{"category": "phone", "value": value, "decision": decision}}, "reason": "Checked by the person assessed."}
	w := request(s, "POST", "/api/cases/"+id+"/facts", body, true)
	var v View
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("%s %s: %d %s", decision, value, w.Code, w.Body.String())
	}
	return v
}

// A number beside the name on a confirmed group post waits for the subject;
// their answer is saved as a new snapshot and can be changed later.
func TestSubjectConfirmsOrRejectsContactsFoundOnPosts(t *testing.T) {
	s := newTestServer(t)
	src := []domain.Source{{URL: "https://www.facebook.com/groups/1/posts/2/", ObservedAt: "2026-12-01T00:00:00Z", Collector: "fixture"}}
	c := domain.Case{SchemaVersion: "1", Target: domain.Target{ID: "t", Name: "Mira Example Putri"},
		Candidates: []domain.Candidate{{ID: "post", Decision: "CONFIRM", ProfileURL: "https://www.facebook.com/groups/1/posts/2/"}},
		Evidence: []domain.Evidence{
			{ID: "title", CandidateID: "post", Type: "search_title", Value: "Minat Wa:0822 1111 2222 - Facebook", Status: "OBSERVED", Sources: src},
			{ID: "text", CandidateID: "post", Type: "page_text", Value: "Info lomba: hubungi Mira Example Putri di 0813 5555 6666 ya", Status: "OBSERVED", Sources: src},
		}}
	w := request(s, "POST", "/api/import", c, true)
	var imported View
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &imported) != nil {
		t.Fatalf("import: %s", w.Body.String())
	}
	if f := factRow(imported, "082211112222"); f.Value != "" {
		t.Fatalf("another member's number listed as the subject's: %+v", f)
	}
	if f := factRow(imported, "081355556666"); f.Status != "needs_confirmation" || len(f.Places) != 1 || f.Note == "" {
		t.Fatalf("number beside the name should wait for the subject: %+v", f)
	}
	if imported.Briefing.Confirm == "" {
		t.Fatal("briefing does not ask the subject to check the number")
	}
	body := map[string]any{"decisions": []map[string]string{{"category": "phone", "value": "081355556666", "decision": "MINE"}}, "reason": "x"}
	if w := request(s, "POST", "/api/cases/"+imported.ID+"/facts", body, false); w.Code != 403 {
		t.Fatalf("answer without token: %d", w.Code)
	}

	mine := answer(t, s, imported.ID, "0813 5555 6666", "MINE")
	if f := factRow(mine, "081355556666"); f.Status != "mine" || mine.Briefing.Confirm != "" {
		t.Fatalf("confirmed number not counted: %+v", f)
	}
	parent, err := s.read(imported.ID)
	if err != nil || len(parent.FactReviews) != 0 {
		t.Fatal("parent snapshot was modified")
	}
	audit, err := os.ReadFile(filepath.Join(s.options.DataDir, mine.ID+".audit.json"))
	if err != nil || !bytes.Contains(audit, []byte(`"action": "review-facts"`)) || !bytes.Contains(audit, []byte(`"parent": "`+imported.ID+`"`)) {
		t.Fatalf("audit: %s, %v", audit, err)
	}

	notMine := answer(t, s, mine.ID, "+62 813-5555-6666", "NOT_MINE")
	if f := factRow(notMine, "081355556666"); f.Status != "not_mine" {
		t.Fatalf("rejected number still counted: %+v", f)
	}
	if w := request(s, "POST", "/api/cases/"+notMine.ID+"/facts", map[string]any{"decisions": []map[string]string{{"category": "phone", "value": "081355556666", "decision": "NOT_MINE"}}, "reason": "again"}, true); w.Code != 422 {
		t.Fatalf("repeating an answer should change nothing: %d", w.Code)
	}
	undone := answer(t, s, notMine.ID, "081355556666", "PENDING")
	if f := factRow(undone, "081355556666"); f.Status != "needs_confirmation" {
		t.Fatalf("undo did not restore the question: %+v", f)
	}
}
