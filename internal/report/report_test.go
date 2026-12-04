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
		"Exposure score (PES)",
		"In plain words",
		"Confirmed profiles and public sources",
		"What is exposed",
		"How the score is built",
		"What kinds of phishing messages your public facts support",
		"Public hooks",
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
	if !strings.Contains(out, "No confirmed profile") || strings.Contains(out, "What to hide first") {
		t.Fatal("an unreviewed case should explain why it has no score and offer no cuts")
	}
	if !strings.Contains(out, "no authorization is needed") {
		t.Fatal("the demo should say why it has no authorization record")
	}
}

func TestPlainSummaryNamesConcreteInterests(t *testing.T) {
	pes := 70.0
	r := domain.Report{
		PES:       &pes,
		Scenarios: []domain.Scenario{{ID: "community_event", Support: 0.67}, {ID: "campus_request", Support: 0.5}},
		Attributions: &domain.Attributions{Facts: []domain.Attribution{
			{Category: "hobby", Value: "Pokémon", CandidateID: "a"},
			{Category: "hobby", Value: "Pokémon", CandidateID: "b"},
			{Category: "hobby", Value: "Trading card games", CandidateID: "a"},
			{Category: "email", Value: "mira@example.test", CandidateID: "a"},
		}},
		Remediation: &domain.Remediation{Threshold: 0.5, PESBefore: 70, Options: []domain.RemediationOption{{
			PESAfter: 55,
			Actions:  []domain.RemediationStep{{Category: "hobby", Value: "Pokémon"}, {Category: "hobby", Value: "Pokémon"}},
		}}},
	}
	p := Plain(r, 0, "")
	if !strings.Contains(p.Lead, "3 distinct facts") {
		t.Errorf("lead does not count distinct facts: %q", p.Lead)
	}
	points := strings.Join(p.Points, " ")
	for _, want := range []string{"Pokémon", "Trading card games", "1 email"} {
		if !strings.Contains(points, want) {
			t.Errorf("plain points miss %q: %q", want, points)
		}
	}
	if strings.Count(points, "Pokémon") != 1 {
		t.Errorf("repeated interest was not deduplicated: %q", points)
	}
	if !strings.Contains(p.Action, "hide Pokémon") {
		t.Errorf("action does not name the concrete value: %q", p.Action)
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
		open:        {Summary: "Test narrative.", PersonalizedExample: "Test example about the person and two facts.", WhyBelievable: "These facts line up.", AttackerExamples: []string{"Test action."}, Mitigations: []string{"Test mitigation."}, FactsUsed: []string{"Email (x)"}},
		"no_such_x": {Summary: "should not appear", PersonalizedExample: "x", WhyBelievable: "x", AttackerExamples: []string{"x"}, Mitigations: []string{"y"}},
	}}
	var b bytes.Buffer
	if err := Render(&b, in); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"Test narrative.", "A believable version (illustration, not a message)", "Test example about the person and two facts.", "Why it could work", "These facts line up.", "How an attacker could use it", "Test action.", "Test mitigation.", "written by the local model", "qwen2.5:7b"} {
		if !strings.Contains(out, want) {
			t.Errorf("narrative report misses %q", want)
		}
	}
	if strings.Contains(out, "should not appear") {
		t.Error("a narrative for a scenario not in the report was rendered")
	}
}

func TestSourceKindSeparatesProfilesFromContent(t *testing.T) {
	cases := []struct {
		url     string
		kind    string
		profile bool
	}{
		{"https://www.instagram.com/haikal_satrio/", "Instagram profile", true},
		{"https://www.instagram.com/p/abc123/", "Instagram post", false},
		{"https://www.facebook.com/haikal.dewandaru/", "Facebook profile", true},
		{"https://www.facebook.com/groups/1625765377728736/posts/4113446878960561/", "Facebook group post", false},
		{"https://www.facebook.com/photo.php?fbid=1&set=gm.2&type=3", "Facebook photo", false},
		{"https://id.linkedin.com/in/haikal-satrio", "LinkedIn profile", true},
		{"https://www.youtube.com/watch?v=AbLEvmg0EaY", "YouTube video", false},
		{"https://anyflip.com/yiusi/pika/basic", "Document", false},
	}
	for _, c := range cases {
		kind, profile := sourceKind(c.url)
		if kind != c.kind || profile != c.profile {
			t.Errorf("sourceKind(%q) = %q/%v, want %q/%v", c.url, kind, profile, c.kind, c.profile)
		}
	}
}

func TestReportLabelsGroupPostsAsSourcesNotAccounts(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	for i := range c.Candidates {
		if c.Candidates[i].ID != "demo-instagram" {
			continue
		}
		c.Candidates[i].Label = "WTS - Facebook"
		c.Candidates[i].ProfileURL = "https://www.facebook.com/groups/1625765377728736/posts/4113446878960561/"
	}
	out := render(t, c, p, nil)
	for _, want := range []string{
		"Confirmed profiles",
		"Other public sources",
		"Confirmed profiles and public sources",
		"Facebook group post",
		"not another account and does not prove that they posted it",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report misses %q", want)
		}
	}
	if strings.Contains(out, "Accounts confirmed as the subject's") {
		t.Error("group posts are still framed as confirmed accounts")
	}
}
