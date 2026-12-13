package scoring

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// richCase is a fictional profile with many public details on two accounts.
func richCase() domain.Case {
	ig := account("ig", "https://www.instagram.com/mira.example/")
	li := account("li", "https://www.linkedin.com/in/mira-example")
	return case10([]domain.Candidate{ig, li},
		fact("w", "li", "workplace", "Orbit University"), fact("r", "li", "role", "Lab assistant"),
		fact("m", "li", "email", "mira@example.org"), fact("pr", "li", "professional_relationship", "Supervisor Kevin Example"),
		fact("ph", "ig", "phone", "+62 811 2000 0001"), fact("h", "ig", "hobby", "Bouldering"),
		fact("e", "ig", "public_event", "Orbit CTF 2026"), fact("l", "ig", "location", "Orbit City"),
		fact("id", "ig", "identifier", "NIM 0000000001"), fact("sr", "ig", "personal_relationship", "Sister Rina Example"),
		fact("ed", "ig", "education", "Orbit University"))
}

func withoutCategories(c domain.Case, hide []string) domain.Case {
	h := map[string]bool{}
	for _, cat := range hide {
		h[cat] = true
	}
	out := c
	out.Evidence = nil
	for _, e := range c.Evidence {
		if !h[e.Type] {
			out.Evidence = append(out.Evidence, e)
		}
	}
	return out
}

func TestStagedTargetsReachEachLowerBandAtLeastCost(t *testing.T) {
	p := policy10(t)
	c := richCase()
	r := score(t, c, p)
	if *r.PES < 9 {
		t.Fatalf("fixture should start Critical, got %.1f %s", *r.PES, r.Vector)
	}
	m := r.Remediation
	if len(m.Targets) != 3 || m.Targets[0].Severity != "High" || m.Targets[1].Severity != "Medium" || m.Targets[2].Severity != "Low" {
		t.Fatalf("targets: %+v", m.Targets)
	}
	prev := 0.0
	for _, target := range m.Targets {
		o := target.Option
		if o.PESAfter >= target.Below {
			t.Errorf("%s: PES after %.1f is not below %.1f", target.Severity, o.PESAfter, target.Below)
		}
		if o.Cost < prev {
			t.Errorf("%s costs %.1f, less than the higher band's %.1f", target.Severity, o.Cost, prev)
		}
		prev = o.Cost
		t.Logf("%s: hide %v, cost %.0f, %.1f -> %.1f %s", target.Severity, o.Categories, o.Cost, *r.PES, o.PESAfter, o.VectorAfter)
		// The report's score after hiding matches a fresh calculation.
		after := score(t, withoutCategories(c, o.Categories), p)
		if *after.PES != o.PESAfter {
			t.Errorf("%s: report says %.1f, recalculated %.1f", target.Severity, o.PESAfter, *after.PES)
		}
		// Cheapest means no category can be left public: costs are positive,
		// so a smaller set that still met the target would cost less.
		for i := range o.Categories {
			rest := append(append([]string(nil), o.Categories[:i]...), o.Categories[i+1:]...)
			if s := score(t, withoutCategories(c, rest), p); *s.PES < target.Below {
				t.Errorf("%s: hiding %v without %s already reaches %.1f", target.Severity, rest, o.Categories[i], *s.PES)
			}
		}
	}
	// A band is a smaller first step than closing every scenario.
	if full := m.Options[0]; full.PESAfter < m.Targets[1].Below && m.Targets[1].Option.Cost > full.Cost {
		t.Errorf("Medium target costs %.1f, more than closing every scenario (%.1f)", m.Targets[1].Option.Cost, full.Cost)
	}
}

func TestStagedTargetsSkipBandsTheScoreIsAlreadyIn(t *testing.T) {
	p := policy10(t)
	ig := account("ig", "https://www.instagram.com/mira.example/")
	r := score(t, case10([]domain.Candidate{ig}, fact("h", "ig", "hobby", "Bouldering")), p)
	if *r.PES >= 7 {
		t.Fatalf("fixture should be below High, got %.1f", *r.PES)
	}
	for _, target := range r.Remediation.Targets {
		if target.Below > *r.PES {
			t.Errorf("target %s (below %.1f) for a score of %.1f", target.Severity, target.Below, *r.PES)
		}
	}
}

func TestStagedTargetsOnlyUnderPES10(t *testing.T) {
	c, p := fixture(t)
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Remediation != nil && len(r.Remediation.Targets) > 0 {
		t.Errorf("experimental formula got severity targets: %+v", r.Remediation.Targets)
	}
}
