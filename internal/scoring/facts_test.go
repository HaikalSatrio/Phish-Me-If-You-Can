package scoring

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func held(r domain.Report, value string) string {
	for _, h := range r.HeldFacts {
		if domain.FactKey(h.Category, h.Value) == domain.FactKey(h.Category, value) {
			return h.Reason
		}
	}
	return ""
}

func counted(r domain.Report, category, value string) bool {
	for _, f := range r.DerivedFacts {
		if f.Category == category && domain.FactKey(category, f.Value) == domain.FactKey(category, value) {
			return true
		}
	}
	return false
}

// A number next to the name on a page that is not the subject's own profile
// may belong to someone else, so it waits for the subject's answer.
func TestContactsAwayFromTheProfileWaitForTheSubject(t *testing.T) {
	c, p := derivedFixture(t)
	c.Candidates[0].ProfileURL = "https://www.facebook.com/groups/1/posts/2/"
	text := c.Evidence[len(c.Evidence)-1]
	text.ID, text.Value = "kevin-post", "Info lomba: hubungi Kevin Example di 0813 5555 6666 ya"
	c.Evidence = append(c.Evidence, text)

	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if counted(r, "phone", "081355556666") || held(r, "081355556666") != "needs_confirmation" {
		t.Fatalf("an unconfirmed number was scored: derived %+v held %+v", r.DerivedFacts, r.HeldFacts)
	}

	at := "2026-12-01T00:00:00Z"
	c.FactReviews = []domain.FactReview{{Category: "phone", Value: "+62 813-5555-6666", Decision: "MINE", At: at, Reason: "my number"}}
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if !counted(r, "phone", "081355556666") {
		t.Fatalf("a confirmed number was not scored: %+v", r.HeldFacts)
	}

	// "Not mine" keeps an observed fact out too, and the answer can be taken back.
	c.FactReviews = append(c.FactReviews, domain.FactReview{Category: "email", Value: "Kevin@Example.org", Decision: "NOT_MINE", At: at, Reason: "old work address of someone else"})
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if held(r, "kevin@example.org") != "not_mine" {
		t.Fatalf("not-mine email still scored: %+v", r.HeldFacts)
	}
	for _, id := range r.Dimensions["contactability"].EvidenceIDs {
		if id == "kevin-3" {
			t.Fatal("not-mine email still counts as a way to reach the subject")
		}
	}
	c.FactReviews = append(c.FactReviews, domain.FactReview{Category: "email", Value: "kevin@example.org", Decision: "PENDING", At: at, Reason: "undo"})
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if held(r, "kevin@example.org") != "" {
		t.Fatal("a withdrawn answer still holds the fact back")
	}
}

func TestOldEventsGoStaleButLastingTiesDoNot(t *testing.T) {
	for _, tc := range []struct {
		value     string
		collected int
		after     int
		want      bool
	}{
		{"TECHCOMFEST 2015", 2026, 2, true},
		{"TECHCOMFEST 2024", 2026, 2, false},
		{"Juara 2 Lomba 2016-2025", 2026, 2, false},
		{"Example community conference", 2026, 2, false},
		{"TECHCOMFEST 2015", 0, 2, false},
		{"SMP Nasional Satu 2015", 2026, 0, false},
		{"Kelas 2030", 2026, 2, false},
	} {
		if got := stale(tc.value, tc.collected, tc.after); got != tc.want {
			t.Errorf("stale(%q, %d, %d) = %v, want %v", tc.value, tc.collected, tc.after, got, tc.want)
		}
	}
}
