package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func demo(t *testing.T, decision string) (domain.Case, domain.Policy) {
	t.Helper()
	var c domain.Case
	if err := storage.Read("../../fixtures/linked-accounts-demo.json", &c); err != nil {
		t.Fatal(err)
	}
	c, err := evidence.Normalize(c)
	if err != nil {
		t.Fatal(err)
	}
	var p domain.Policy
	if err := storage.Read("../../configs/experimental-v2.json", &p); err != nil {
		t.Fatal(err)
	}
	if decision == "" {
		return c, p
	}
	choices := []domain.CandidateDecision{}
	for _, x := range c.Candidates {
		choices = append(choices, domain.CandidateDecision{CandidateID: x.ID, Decision: decision})
	}
	c, err = identity.Review(c, choices, "Synthetic fixture review", time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return c, p
}

func render(t *testing.T, c domain.Case, p domain.Policy, auth *Authorization) string {
	t.Helper()
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Render(&b, Input{ID: "demo", Demo: true, Case: c, Report: r, Policy: p, Authorization: auth, GeneratedAt: time.Unix(0, 0)}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestReportCarriesEveryStep(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	out := render(t, c, p, &Authorization{Basis: "Own accounts", Scope: "Mira Example"})
	for _, want := range []string{
		"Synthetic demo case",
		"Experimental PES",
		"Accounts confirmed as the subject",
		"What is exposed",
		"How the score is built",
		"Pretexts the facts support",
		"Campus request",
		"What to hide first",
		"Most effective first step",
		"Own accounts",
		"Limitations",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report misses %q", want)
		}
	}
	// Self-contained: no scripts and nothing fetched from elsewhere.
	for _, banned := range []string{"<script", "<link", "@import", "<iframe"} {
		if strings.Contains(out, banned) {
			t.Errorf("report contains %q", banned)
		}
	}
}

func TestReportExplainsMissingScore(t *testing.T) {
	c, p := demo(t, "")
	out := render(t, c, p, nil)
	if !strings.Contains(out, "No account is confirmed") || strings.Contains(out, "What to hide first") {
		t.Fatal("an unreviewed case should explain why it has no score and offer no cuts")
	}
	if !strings.Contains(out, "no authorization is needed") {
		t.Fatal("the demo should say why it has no authorization record")
	}
}

func TestReportEscapesCollectedText(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	c.Target.Name = `<img src=x onerror=alert(1)>`
	out := render(t, c, p, nil)
	if strings.Contains(out, "<img") || !strings.Contains(out, "&lt;img") {
		t.Fatal("collected text must be escaped")
	}
}

func TestSourceURLSkipsLocalSearchEngine(t *testing.T) {
	ev := map[string]domain.Evidence{
		"a": {Sources: []domain.Source{{URL: "http://127.0.0.1:8888/search?q=x"}}},
		"b": {Sources: []domain.Source{{URL: "http://localhost/x"}, {URL: "https://example.org/p"}}},
	}
	if got := sourceURL([]string{"a"}, ev); got != "" {
		t.Fatalf("loopback source kept: %q", got)
	}
	if got := sourceURL([]string{"a", "b"}, ev); got != "https://example.org/p" {
		t.Fatalf("got %q", got)
	}
	if got := clean("‪Yohan‬"); got != "Yohan" {
		t.Fatalf("bidi marks kept: %q", got)
	}
}

func TestReportRendersNarrativeOnlyForOpenScenarios(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	// Seed a narrative for the first open scenario and a bogus closed id.
	_, seeds, _ := NarrationSeeds(Input{Case: c, Report: r, Policy: p})
	if len(seeds) == 0 {
		t.Fatal("expected at least one open scenario in the demo")
	}
	open := seeds[0].ID
	in := Input{ID: "demo", Demo: true, Case: c, Report: r, Policy: p, GeneratedAt: time.Unix(0, 0), NarrativeModel: "qwen2.5:7b", Narratives: map[string]Narrative{
		open:        {Summary: "Narasi uji.", AttackerExamples: []string{"Contoh langkah."}, Mitigations: []string{"Mitigasi."}, FactsUsed: []string{"Email (x)"}},
		"no_such_x": {Summary: "should not appear", AttackerExamples: []string{"x"}, Mitigations: []string{"y"}},
	}}
	var b bytes.Buffer
	if err := Render(&b, in); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"Narasi uji.", "Contoh langkah penyerang", "Contoh langkah.", "Mitigasi.", "dibuat oleh model lokal", "qwen2.5:7b"} {
		if !strings.Contains(out, want) {
			t.Errorf("narrative report misses %q", want)
		}
	}
	if strings.Contains(out, "should not appear") {
		t.Error("a narrative for a scenario not in the report was rendered")
	}
}
