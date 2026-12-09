package scoring

// Properties PES needs as an exposure measure, whatever its formula:
//
//   - publishing one more fact never lowers the score;
//   - a single hobby, read with the collector's own annotations, is Low.
//
// The experimental formula broke both: discoverability and linkability were
// means, so a weakly discoverable extra fact pulled them down, and with the
// collector's constant annotations those two dimensions added the same points
// to every scored case. These tests run against the PES 1.0 draft policy the
// UI and CLI use, and fail on a violation.

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

// lowBand is the upper bound of the Low severity (Severity10).
const lowBand = 4.0

// propertyCase loads the synthetic Kevin fixture under the policy the local
// UI uses and checks that it scores.
func propertyCase(t *testing.T) (domain.Case, domain.Policy, domain.Report) {
	t.Helper()
	var c domain.Case
	var p domain.Policy
	if err := storage.Read("../../fixtures/kevin.json", &c); err != nil {
		t.Fatal(err)
	}
	if err := storage.Read("../../configs/pes-1.0-draft.json", &p); err != nil {
		t.Fatal(err)
	}
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.PES == nil {
		t.Fatalf("fixture no longer scores: status %s", r.Status)
	}
	return c, p, r
}

// scoredOfType returns the first evidence item of the type that the report
// counted as a fact.
func scoredOfType(t *testing.T, c domain.Case, r domain.Report, typ string) domain.Evidence {
	t.Helper()
	scored := map[string]bool{}
	for _, id := range r.ScoredIDs {
		scored[id] = true
	}
	for _, e := range c.Evidence {
		if scored[e.ID] && e.Type == typ {
			return e
		}
	}
	t.Fatalf("fixture has no scored %s fact", typ)
	return domain.Evidence{}
}

func TestAddingAPublicFactNeverLowersPES(t *testing.T) {
	// Each extra fact is a second value of a category the subject already
	// exposes, found on the same page but hard to discover. It adds a contact
	// channel or a hook and takes nothing away, so exposure cannot fall.
	// Workplace and role are left out on purpose: two different values of
	// those are a conflict that the formula sets aside for review.
	for _, tc := range []struct{ typ, value string }{
		{"email", "second@example.org"},
		{"hobby", "Chess club"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			c, p, base := propertyCase(t)
			extra := scoredOfType(t, c, base, tc.typ)
			extra.ID = "property-extra-" + tc.typ
			extra.Value = tc.value
			extra.Discoverability = 0.05
			c.Evidence = append(append([]domain.Evidence(nil), c.Evidence...), extra)
			more, err := Calculate(c, p)
			if err != nil {
				t.Fatal(err)
			}
			if more.PES == nil {
				t.Fatalf("adding a fact removed the score: status %s", more.Status)
			}
			if *more.PES < *base.PES {
				t.Errorf("adding one more %s fact lowered PES from %.1f (%s) to %.1f (%s)",
					tc.typ, *base.PES, base.Vector, *more.PES, more.Vector)
			}
		})
	}
}

func TestOneHobbyAloneIsLowExposure(t *testing.T) {
	c, p, base := propertyCase(t)
	// Annotate the fact the way a real search does, from the collector
	// configuration the CLI and local UI use by default.
	var collector struct {
		Discoverability    float64 `json:"discoverability"`
		EvidenceConfidence float64 `json:"evidence_confidence"`
	}
	raw, err := os.ReadFile("../../configs/collector-default-v3.json")
	if err != nil {
		t.Fatal(err)
	}
	// Only the two annotations matter here; the rest of the file is the
	// collector's business.
	if err := json.Unmarshal(raw, &collector); err != nil {
		t.Fatal(err)
	}
	hobby := scoredOfType(t, c, base, "hobby")
	hobby.Discoverability = collector.Discoverability
	hobby.Confidence = collector.EvidenceConfidence
	c.Evidence = []domain.Evidence{hobby}
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.PES == nil {
		t.Fatalf("one confirmed hobby did not score: status %s", r.Status)
	}
	if *r.PES >= lowBand {
		t.Errorf("one hobby scored %.1f %s (%s); Low is below %.0f", *r.PES, r.Severity, r.Vector, lowBand)
	}
}
