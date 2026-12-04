package enrich

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/extract"
)

// claimCase extracts one employment claim with the rules pipeline and marks
// it as a model proposal, which needs operator acceptance before it reaches
// the role summary.
func claimCase(t *testing.T) domain.Case {
	t.Helper()
	c := domain.Case{SchemaVersion: "1", Target: domain.Target{ID: "test", Name: "Ayu Lestari"}, Candidates: []domain.Candidate{{ID: "ayu", Decision: "PENDING"}}, Evidence: []domain.Evidence{{ID: "doc", CandidateID: "ayu", Type: "page_text", Value: "Ayu Lestari works as Engineer at Orbit Labs.", Status: "OBSERVED", Sources: []domain.Source{{URL: "https://example.org/ayu", ObservedAt: "2026-10-24T00:00:00Z", Collector: "fixture"}}}}}
	c, err := Run(context.Background(), c, extract.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Relations) == 0 {
		t.Fatal("fixture produced no claim")
	}
	c.Relations[0].Method = "ollama/" + extract.RelationVersion
	Reproject(&c)
	return c
}

func TestReviewRelationsProjectsAcceptedClaimsAndKeepsInput(t *testing.T) {
	c := claimCase(t)
	id := c.Relations[0].ID
	if c.Candidates[0].Role != "" {
		t.Fatalf("unreviewed model claim reached the summary: %q", c.Candidates[0].Role)
	}
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	got, changed, err := ReviewRelations(c, []RelationChoice{{RelationID: id, Decision: "ACCEPT"}}, "  Quote states the role  ", at)
	if err != nil {
		t.Fatal(err)
	}
	review := got.Relations[0].Reviews
	if changed != 1 || got.Candidates[0].Role != "Engineer" || len(review) != 1 || review[0].Reason != "Quote states the role" || review[0].At != "2026-12-04T00:00:00Z" {
		t.Fatalf("accepted claim not recorded or projected: changed=%d role=%q reviews=%+v", changed, got.Candidates[0].Role, review)
	}
	if got.Relations[0].Status != "UNVERIFIED" || got.Candidates[0].Decision != "PENDING" {
		t.Fatal("claim review changed claim status or identity decision")
	}
	if len(c.Relations[0].Reviews) != 0 {
		t.Fatal("input case was modified")
	}
	if _, _, err := ReviewRelations(got, []RelationChoice{{RelationID: id, Decision: "ACCEPT"}}, "again", at); err == nil || !strings.Contains(err.Error(), "no claim decision changed") {
		t.Fatalf("repeated decision recorded: %v", err)
	}
	rejected, _, err := ReviewRelations(got, []RelationChoice{{RelationID: id, Decision: "REJECT"}}, "Quote is about someone else", at.Add(time.Minute))
	if err != nil || rejected.Candidates[0].Role != "" {
		t.Fatalf("rejected claim still projected: %v %q", err, rejected.Candidates[0].Role)
	}
	reset, _, err := ReviewRelations(rejected, []RelationChoice{{RelationID: id, Decision: "PENDING"}}, "Reopened", at.Add(2*time.Minute))
	if err != nil || domain.RelationDecision(reset.Relations[0]) != "PENDING" || len(reset.Relations[0].Reviews) != 3 {
		t.Fatalf("reset failed or lost history: %v %+v", err, reset.Relations[0].Reviews)
	}
}

func TestReviewRelationsRejectsInvalidRequests(t *testing.T) {
	c := claimCase(t)
	id := c.Relations[0].ID
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		choices []RelationChoice
		reason  string
	}{
		"no decisions": {nil, "reason"},
		"no reason":    {[]RelationChoice{{RelationID: id, Decision: "ACCEPT"}}, "   "},
		"long reason":  {[]RelationChoice{{RelationID: id, Decision: "ACCEPT"}}, strings.Repeat("x", 2001)},
		"unknown":      {[]RelationChoice{{RelationID: "missing", Decision: "ACCEPT"}}, "reason"},
		"decision":     {[]RelationChoice{{RelationID: id, Decision: "CONFIRM"}}, "reason"},
		"duplicate":    {[]RelationChoice{{RelationID: id, Decision: "ACCEPT"}, {RelationID: id, Decision: "REJECT"}}, "reason"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := ReviewRelations(c, tc.choices, tc.reason, at); err == nil {
				t.Fatal("invalid claim review accepted")
			}
		})
	}
}
