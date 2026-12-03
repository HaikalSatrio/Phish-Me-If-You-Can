package evidence

import (
	"strings"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func kevinCase(t *testing.T) domain.Case {
	t.Helper()
	var c domain.Case
	if err := storage.Read("../../fixtures/kevin.json", &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// inferredFrom adds an inferred fact resting on the first Kevin observation.
func inferredFrom(c *domain.Case, quote string) *domain.Evidence {
	parent := c.Evidence[0]
	c.Evidence = append(c.Evidence, domain.Evidence{
		ID: "kevin-inferred", CandidateID: parent.CandidateID, Type: "role", Value: "Engineer",
		Status: "INFERRED", Confidence: 0.5, SupportingIDs: []string{parent.ID},
		InferenceRule: "test-rule", InferenceQuote: quote,
	})
	return &c.Evidence[len(c.Evidence)-1]
}

func withClock(t *testing.T, at time.Time) {
	t.Helper()
	previous := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = previous })
}

func TestRecordedTimesCannotBeInTheFuture(t *testing.T) {
	withClock(t, time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC))
	ahead := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC).Add(ClockSkew + time.Minute).Format(time.RFC3339)
	drift := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC).Add(ClockSkew - time.Minute).Format(time.RFC3339)
	for name, mutate := range map[string]func(*domain.Case, string){
		"source": func(c *domain.Case, at string) { c.Evidence[0].Sources[0].ObservedAt = at },
		"identity_review": func(c *domain.Case, at string) {
			var decisions []domain.CandidateDecision
			for _, p := range c.Candidates {
				decisions = append(decisions, domain.CandidateDecision{CandidateID: p.ID, Decision: p.Decision})
			}
			c.IdentityReviews = []domain.IdentityReview{{At: at, Reason: "checked", Decisions: decisions}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := kevinCase(t)
			mutate(&c, drift)
			if _, err := Normalize(c); err != nil {
				t.Fatalf("clock drift within %s rejected: %v", ClockSkew, err)
			}
			c = kevinCase(t)
			mutate(&c, ahead)
			if _, err := Normalize(c); err == nil || !strings.Contains(err.Error(), "future") && !strings.Contains(err.Error(), "identity review") {
				t.Fatalf("future %s time accepted: %v", name, err)
			}
		})
	}
}

func TestSourceURLsCannotCarryCredentials(t *testing.T) {
	c := kevinCase(t)
	c.Evidence[0].Sources[0].URL = "https://user:secret@example.org/profile"
	if _, err := Normalize(c); err == nil {
		t.Fatal("source URL with credentials accepted")
	}
	c = kevinCase(t)
	c.Receipts = []domain.CollectionReceipt{{
		Platform: "github", URL: "https://token@example.org/", ObservedAt: "2026-10-18T00:00:00Z",
		Status: "BLOCKED", Rule: "test", Reason: "login",
	}}
	if _, err := Normalize(c); err == nil {
		t.Fatal("receipt URL with credentials accepted")
	}
}

func TestInferenceQuoteMustComeFromSupportingEvidence(t *testing.T) {
	c := kevinCase(t)
	parent := c.Evidence[0].Value
	// Case and spacing differences are normalization, not a different quote.
	inferredFrom(&c, "  "+strings.ToUpper(parent)+" ")
	if _, err := Normalize(c); err != nil {
		t.Fatalf("quote taken from supporting evidence rejected: %v", err)
	}
	c = kevinCase(t)
	inferredFrom(&c, "text that no supporting observation contains")
	if _, err := Normalize(c); err == nil || !strings.Contains(err.Error(), "inference quote") {
		t.Fatalf("invented inference quote accepted: %v", err)
	}
}

func TestInferenceDetailsBelongToInferences(t *testing.T) {
	c := kevinCase(t)
	c.Evidence[0].InferenceRule = "test-rule"
	if _, err := Normalize(c); err == nil {
		t.Fatal("observed evidence with an inference rule accepted")
	}
	// Older pipelines kept the trail of an inference they rejected.
	c = kevinCase(t)
	inferredFrom(&c, "").Status = "REJECTED"
	if _, err := Normalize(c); err != nil {
		t.Fatalf("rejected inference with its audit trail refused: %v", err)
	}
}

func TestInferenceAlternativesAreChecked(t *testing.T) {
	for name, alt := range map[string]domain.InferenceAlternative{
		"confidence": {Value: "Manager", Rule: "r", Confidence: 1.5},
		"value":      {Value: " ", Rule: "r", Confidence: 0.2},
		"rule":       {Value: "Manager", Confidence: 0.2},
	} {
		t.Run(name, func(t *testing.T) {
			c := kevinCase(t)
			inferredFrom(&c, "").InferenceAlternatives = []domain.InferenceAlternative{alt}
			if _, err := Normalize(c); err == nil {
				t.Fatal("invalid inference alternative accepted")
			}
		})
	}
}

func TestStandingFactsCannotRestOnRejectedEvidence(t *testing.T) {
	c := kevinCase(t)
	c.Evidence[0].Status = "REJECTED"
	inferredFrom(&c, "")
	if _, err := Normalize(c); err == nil || !strings.Contains(err.Error(), "status REJECTED") {
		t.Fatalf("inference from rejected evidence accepted: %v", err)
	}
}
