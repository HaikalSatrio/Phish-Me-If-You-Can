package webui

import (
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func TestAddedAccountJoinsTheCaseAsTheSubjects(t *testing.T) {
	c := domain.Case{
		SchemaVersion: "1",
		Target:        domain.Target{ID: "t", Name: "Mira"},
		Search:        &domain.SearchSession{ID: "s", Name: "Mira", Provider: "web"},
		Candidates: []domain.Candidate{
			{ID: "a", ProfileURL: "https://www.linkedin.com/in/mira-demo", RequiresReview: true, Decision: "CONFIRM", Matches: []string{}, Contradictions: []string{}, Missing: []string{}},
			{ID: "b", ProfileURL: "https://other.example/mira", RequiresReview: true, Decision: "UNSURE", Matches: []string{}, Contradictions: []string{}, Missing: []string{}},
		},
		IdentityReviews: []domain.IdentityReview{{At: "2026-12-01T00:00:00Z", Reason: "first", Decisions: []domain.CandidateDecision{{CandidateID: "a", Decision: "CONFIRM"}, {CandidateID: "b", Decision: "UNSURE"}}}},
	}
	link, err := accountURL("instagram.com/mira.example/")
	if err != nil || link != "https://instagram.com/mira.example/" {
		t.Fatalf("link %q, %v", link, err)
	}
	out, id, err := addAccount(c, link, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	var added domain.Candidate
	for _, p := range out.Candidates {
		if p.ID == id {
			added = p
		}
	}
	if added.Decision != "CONFIRM" || added.Username != "mira.example" || len(out.Candidates) != 3 {
		t.Fatalf("added %+v of %d", added, len(out.Candidates))
	}
	for _, p := range out.Candidates {
		if p.ID == "b" && p.Decision != "UNSURE" {
			t.Fatalf("other decisions changed: %+v", p)
		}
	}
	// The same page again marks it rather than adding it twice.
	again, sameID, err := addAccount(out, "https://www.instagram.com/mira.example", time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC))
	if err != nil || sameID != id || len(again.Candidates) != 3 {
		t.Fatalf("duplicate add: %s %d %v", sameID, len(again.Candidates), err)
	}
	for _, bad := range []string{"", "not a link", "javascript:alert(1)", "https://user:pw@example.com/", "http://localhost:8787/x"} {
		if _, err := accountURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
