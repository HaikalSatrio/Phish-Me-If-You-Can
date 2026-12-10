package webui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/assessment"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/report"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

// Examples the local model wrote are saved with the case, shown on the
// Output cards and printed in the report without asking the model again.
func TestSavedNarrativesReachTheViewAndTheReport(t *testing.T) {
	s := newTestServer(t)
	if w := request(s, "POST", "/api/cases/demo/narratives", struct{}{}, true); w.Code != 422 {
		t.Fatalf("without a local model the endpoint should refuse: %d", w.Code)
	}
	c, err := s.read("demo")
	if err != nil {
		t.Fatal(err)
	}
	choices := []domain.CandidateDecision{}
	for _, x := range c.Candidates {
		choices = append(choices, domain.CandidateDecision{CandidateID: x.ID, Decision: "CONFIRM"})
	}
	if c, err = identity.Review(c, choices, "Synthetic fixture review", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := s.save("cccccccccccccccccccccccc", c, Audit{Action: "review"}); err != nil {
		t.Fatal(err)
	}
	id := "cccccccccccccccccccccccc"
	if err := storage.Replace(filepath.Join(s.options.DataDir, id+".scenarios.json"), []assessment.Scenario{}); err != nil {
		t.Fatal(err)
	}
	r, err := s.view(id, c)
	if err != nil {
		t.Fatal(err)
	}
	open := ""
	for _, m := range r.Briefing.Messages {
		if m.Possible {
			open = m.ID
			break
		}
	}
	if open == "" {
		t.Skip("the demo has no open scam message")
	}
	if err := s.saveNarratives(id, map[string]report.Narrative{open: {Summary: "Saved summary.", PersonalizedExample: "Saved example text.", WhyBelievable: "Saved reason."}}); err != nil {
		t.Fatal(err)
	}
	w := request(s, "GET", "/api/cases/"+id, nil, false)
	var v struct {
		Briefing struct {
			Messages []struct {
				ID        string
				Narrative *struct {
					PersonalizedExample string `json:"personalized_example"`
				}
			}
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range v.Briefing.Messages {
		if m.ID == open && m.Narrative != nil && m.Narrative.PersonalizedExample == "Saved example text." {
			found = true
		}
	}
	if !found {
		t.Fatal("the case view should carry the saved example")
	}
	if html := request(s, "GET", "/api/cases/"+id+"/report", nil, false).Body.String(); !strings.Contains(html, "Saved example text.") {
		t.Fatal("the report should print the saved example")
	}
}
