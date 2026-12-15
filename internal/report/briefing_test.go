package report

import (
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
)

func briefingCase() (domain.Case, domain.Report) {
	c := domain.Case{SchemaVersion: "1", Target: domain.Target{ID: "t", Name: "Mira Example"}, Candidates: []domain.Candidate{
		{ID: "ig", Label: "@mira", ProfileURL: "https://www.instagram.com/mira/", Decision: "CONFIRM"},
		{ID: "fb1", Label: "Minat Wa:0822 2988 3567 - Facebook", ProfileURL: "https://www.facebook.com/groups/1/posts/2/", Decision: "CONFIRM"},
		{ID: "fb2", Label: "Wts - Facebook", ProfileURL: "https://www.facebook.com/groups/1/posts/3/", Decision: "CONFIRM"},
		{ID: "other", Label: "Someone else", ProfileURL: "https://example.org/x", Decision: "REJECT"},
	}}
	pes := 71.3
	r := domain.Report{
		PES:            &pes,
		IdentityStates: map[string]string{"ig": "ACCEPTED", "fb1": "ACCEPTED", "fb2": "ACCEPTED", "other": "REJECTED"},
		Scenarios: []domain.Scenario{
			{ID: "work_related_request", Support: 0.25, Met: []string{"public_event"}, Missing: []string{"workplace", "professional_relationship", "email"}},
			{ID: "community_event", Support: 0.67, Met: []string{"hobby", "public_event"}, Missing: []string{"email"}},
		},
		Attributions: &domain.Attributions{Facts: []domain.Attribution{
			{Category: "username", Value: "mira", CandidateID: "ig", Shapley: 28},
			{Category: "phone", Value: "0822-2988-3567", CandidateID: "fb1", Shapley: 10},
			{Category: "phone", Value: "082229883567", CandidateID: "fb2", Shapley: 10},
			{Category: "public_event", Value: "TECHCOMFEST 2026", CandidateID: "ig", Shapley: 5},
			{Category: "hobby", Value: "Pokémon", CandidateID: "fb1", Shapley: 1},
			{Category: "hobby", Value: "Pokémon", CandidateID: "fb2", Shapley: 1},
			{Category: "hobby", Value: "Trading card games", CandidateID: "fb1", Shapley: 1},
			{Category: "hobby", Value: "Music", CandidateID: "ig", Shapley: 0.5},
			{Category: "hobby", Value: "Chess", CandidateID: "ig", Shapley: 0.3},
		}},
		Remediation: &domain.Remediation{Threshold: 0.5, PESBefore: 71.3, Options: []domain.RemediationOption{{
			Categories: []string{"public_event"}, PESAfter: 48,
			Support: map[string]float64{"community_event": 0.33, "work_related_request": 0},
			Actions: []domain.RemediationStep{{Category: "public_event", Value: "TECHCOMFEST 2026", CandidateID: "ig"}},
		}}},
	}
	return c, r
}

func TestBriefingSpeaksPlainly(t *testing.T) {
	c, r := briefingCase()
	b := Brief(c, r, 0)
	if !b.Scored || b.Level != "High" || b.LevelKey != "high" || b.Score != 71 {
		t.Fatalf("level: %+v", b)
	}
	if !strings.Contains(b.Headline, "feels personal to you") || !strings.Contains(b.Headline, "reach you directly") {
		t.Errorf("headline: %q", b.Headline)
	}
	if !strings.Contains(b.Context, "4 public pages") || !strings.Contains(b.Context, "confirmed 3 as yours: 1 profile and 2 posts, photos, or documents that mention you") {
		t.Errorf("context: %q", b.Context)
	}
	if len(b.Findings) < 3 || b.Findings[0].Title != "Your username" || b.Findings[1].Title != "Your phone number" {
		t.Fatalf("findings order: %+v", b.Findings)
	}
	phone := b.Findings[1]
	if phone.Values != "0822-2988-3567" || phone.Impact != "Major" || phone.Where != "Found on 2 Facebook group posts." {
		t.Errorf("phone finding: %+v", phone)
	}
	for _, f := range b.Findings {
		if f.Kind == "interests" && f.Values != "Pokémon, Trading card games, Music and 1 more" {
			t.Errorf("interests not grouped and trimmed: %q", f.Values)
		}
	}
	for _, banned := range []string{"Shapley", "PES", "scenario", "prerequisite", "threshold", "cost"} {
		text := b.Headline + b.Context + b.Outcome
		for _, f := range b.Findings {
			text += f.Title + f.Why + f.Where
		}
		for _, m := range b.Messages {
			text += m.Title + m.Description + m.Status + m.Why
		}
		for _, s := range b.Steps {
			text += s.Text + s.Reason
		}
		if strings.Contains(strings.ToLower(text), strings.ToLower(banned)) {
			t.Errorf("briefing uses technical word %q", banned)
		}
	}

	if len(b.Messages) != 2 || !b.Messages[0].Possible || b.Messages[0].Status != "Could be written now" || !strings.Contains(b.Messages[0].Why, "Pokémon") {
		t.Fatalf("possible message first with its hooks: %+v", b.Messages)
	}
	if b.Messages[1].Possible || b.Messages[1].Why != "A scammer doesn't know where you work, who you work with, or your email address." {
		t.Errorf("closed message: %+v", b.Messages[1])
	}

	if len(b.Steps) != 2 || !strings.HasPrefix(b.Steps[0].Text, "Remove your phone number from 2 pages") || len(b.Steps[0].Places) != 2 || b.Steps[0].Places[0].URL == "" {
		t.Fatalf("contact step first, with links: %+v", b.Steps)
	}
	if !b.Steps[0].Additional || b.Steps[1].Additional {
		t.Fatalf("only the extra contact suggestion should be outside the projection: %+v", b.Steps)
	}
	if name := b.Steps[0].Places[0].Name; name != "Minat Wa:0822 2988 3567 - Facebook" {
		t.Errorf("page title changed: %q", name)
	}
	if b.Findings[0].Where != "Found on your Instagram profile." {
		t.Errorf("confirmed profile not called yours: %q", b.Findings[0].Where)
	}
	if !strings.Contains(b.Steps[1].Text, "events you took part in (TECHCOMFEST 2026) on 1 page") {
		t.Errorf("remediation step: %q", b.Steps[1].Text)
	}
	if b.Outcome != "Hiding these details lowers your exposure from high to moderate (score 71 to 48), and makes an invite from a group or event you care about hard to write." {
		t.Errorf("outcome: %q", b.Outcome)
	}
}

func TestBriefingExplainsMissingScore(t *testing.T) {
	c, r := briefingCase()
	r.PES = nil
	r.IdentityStates = map[string]string{}
	b := Brief(c, r, 0)
	if b.Scored || b.Level != "" || !strings.Contains(b.Next, "mark the ones that are really yours") {
		t.Fatalf("unscored briefing: %+v", b)
	}
	r.IdentityStates = map[string]string{"ig": "ACCEPTED"}
	r.Coverage, r.MinimumCoverage = 0.4, 0.75
	if b := Brief(c, r, 0); !strings.Contains(b.Next, "Only 40% of the searches finished") {
		t.Errorf("coverage reason: %q", b.Next)
	}
}

// A score from a search where some sources failed is a minimum, and the
// briefing says so instead of presenting it as complete.
func TestBriefingCallsAPartialScoreAMinimum(t *testing.T) {
	c, r := briefingCase()
	r.Coverage, r.MinimumCoverage = 0.5, 0.75
	b := Brief(c, r, 0)
	if !b.Scored || !strings.Contains(b.Next, "Only 50% of the searches finished, so this is a minimum") {
		t.Fatalf("partial score: scored %v next %q", b.Scored, b.Next)
	}
	r.Coverage = 1
	if b := Brief(c, r, 0); b.Next != "" {
		t.Errorf("complete search still called partial: %q", b.Next)
	}
}

// In "People close to you" a name reads as a person, while an @handle reads as
// an account, so the name is listed first when only a few values fit.
func TestContactsFindingListsANameBeforeHandles(t *testing.T) {
	c, r := briefingCase()
	r.Attributions.Facts = append(r.Attributions.Facts,
		domain.Attribution{Category: "personal_relationship", Value: "@jjen_96", CandidateID: "ig", Shapley: 6},
		domain.Attribution{Category: "personal_relationship", Value: "@v3ani19", CandidateID: "ig", Shapley: 5},
		domain.Attribution{Category: "personal_relationship", Value: "Asher", CandidateID: "ig", Shapley: 4},
		domain.Attribution{Category: "personal_relationship", Value: "@hieronimusrudy", CandidateID: "ig", Shapley: 3},
	)
	for _, f := range Brief(c, r, 0).Findings {
		if f.Kind != "contacts" {
			continue
		}
		if !strings.HasPrefix(f.Values, "Asher") {
			t.Fatalf("the name is listed behind the handles: %q", f.Values)
		}
		return
	}
	t.Fatal("no contacts finding")
}

func TestUnscoredFindingsRanksContactFirstWithoutImpact(t *testing.T) {
	cards := map[string]identity.ReviewCard{
		"ig":  {CandidateID: "ig", Title: "@mira", URL: "https://www.instagram.com/mira/"},
		"fb1": {CandidateID: "fb1", Title: "Minat - Facebook", URL: "https://www.facebook.com/groups/1/posts/2/"},
	}
	facts := []domain.Attribution{
		{Category: "hobby", Value: "Pokémon", CandidateID: "ig"},
		{Category: "phone", Value: "0822-2988-3567", CandidateID: "fb1"},
		{Category: "education", Value: "BINUS University", CandidateID: "ig"},
	}
	findings, steps, outcome := unscoredFindings(facts, cards, emailPlaces{})
	if len(findings) == 0 || findings[0].Kind != "phone" {
		t.Fatalf("contact first: %+v", findings)
	}
	for _, f := range findings {
		if f.Impact != "" || f.ImpactKey != "" {
			t.Errorf("impact claimed without a score: %+v", f)
		}
	}
	if len(steps) != 1 || !strings.HasPrefix(steps[0].Text, "Remove your phone number") {
		t.Errorf("contact step: %+v", steps)
	}
	if outcome == "" {
		t.Errorf("outcome missing")
	}
}

func TestBriefingPluralizesSeveralContacts(t *testing.T) {
	c, r := briefingCase()
	r.Attributions.Facts[2].Value = "082110000234"
	b := Brief(c, r, 0)
	if b.Findings[1].Title != "Your phone numbers" || b.Findings[1].Values != "0822-2988-3567, 082110000234" || !strings.HasPrefix(b.Steps[0].Text, "Remove your phone numbers from 2 pages") {
		t.Errorf("several numbers: %+v / %q", b.Findings[1], b.Steps[0].Text)
	}
}

func TestSameContactWrittenTwoWaysIsListedOnce(t *testing.T) {
	phone, email := bucketFor("phone"), bucketFor("email")
	if phone.dedupe("+62 822-2988-3567") != phone.dedupe("0822 2988 3567") {
		t.Error("a +62 number and its local form are listed separately")
	}
	if email.dedupe("Mira@Example.test") != email.dedupe("mira@example.test") {
		t.Error("an email differing only in case is listed twice")
	}
	for score, want := range map[float64]string{10: "Low", 25: "Moderate", 49.9: "Moderate", 50: "High", 75: "Very high"} {
		if got, _ := level(domain.Report{}, score); got != want {
			t.Errorf("level(%v) = %q, want %q", score, got, want)
		}
	}
	pes10 := domain.Report{Vector: "PES:1.0-draft/CC:N/IL:S/PC:L/AL:N/SR:N"}
	for score, want := range map[float64]string{0: "None", 2.2: "Low", 3.9: "Low", 4: "Medium", 6.9: "Medium", 7: "High", 8.9: "High", 9: "Critical", 9.8: "Critical"} {
		if got, key := level(pes10, score); got != want || key != strings.ToLower(want) {
			t.Errorf("PES 1.0 level(%v) = %q/%q, want %q", score, got, key, want)
		}
	}
}

// A PES 1.0 report shows one decimal out of 10, names its severity, keeps an
// account's share out of the details to hide, and survives a 0.0 score.
func TestBriefingOnThePES10Scale(t *testing.T) {
	c, r := briefingCase()
	pes := 6.9
	r.PES, r.Vector, r.Severity = &pes, "PES:1.0-draft/CC:P/IL:S/PC:H/AL:O/SR:P", "Medium"
	r.Attributions.Facts = append(r.Attributions.Facts, domain.Attribution{ID: "account:ig", Category: "account", Value: "@mira", CandidateID: "ig", Source: "account", Shapley: 2})
	r.Remediation.PESBefore, r.Remediation.Options[0].PESAfter = 6.9, 3.6
	b := Brief(c, r, 0)
	if b.Level != "Medium" || b.LevelKey != "medium" || b.Score != 6.9 || b.ScoreText != "6.9 out of 10" || b.Vector != r.Vector {
		t.Fatalf("level: %+v", b)
	}
	for _, f := range b.Findings {
		if f.Kind == "other" || strings.Contains(f.Values, "@mira") && f.Kind != "username" {
			t.Errorf("account share listed as a detail: %+v", f)
		}
	}
	if !strings.Contains(b.Outcome, "from medium to low (score 6.9 to 3.6)") {
		t.Errorf("outcome: %q", b.Outcome)
	}
	zero := 0.0
	r.PES = &zero
	if b := Brief(c, r, 0); b.Level != "None" || b.ScoreText != "0.0 out of 10" {
		t.Errorf("zero score: %+v", b)
	}
}

// Severity targets become plain "one step at a time" stages; a target that
// hides the same categories as the full plan is not repeated.
func TestBriefingListsSmallerFirstSteps(t *testing.T) {
	c, r := briefingCase()
	pes := 9.4
	r.PES, r.Vector, r.Severity = &pes, "PES:1.0-draft/CC:D/IL:M/PC:H/AL:O/SR:C", "Critical"
	r.Remediation.PESBefore = 9.4
	full := r.Remediation.Options[0]
	r.Remediation.Targets = []domain.RemediationTarget{
		{Severity: "High", Below: 9, Option: domain.RemediationOption{Categories: []string{"email", "phone"}, PESAfter: 8.4, Actions: []domain.RemediationStep{
			{Category: "email", Value: "mira@example.org", CandidateID: "ig"}, {Category: "phone", Value: "+62 811 0000 0001", CandidateID: "ig"}, {Category: "phone", Value: "+62 811 0000 0001", CandidateID: "gh"}}}},
		{Severity: "Medium", Below: 7, Option: full},
	}
	b := Brief(c, r, 0)
	if len(b.Stages) != 1 {
		t.Fatalf("stages: %+v", b.Stages)
	}
	s := b.Stages[0]
	if s.Level != "High" || s.Text != "Hide your email address and your phone number" || s.Score != "9.4 → 8.4" || s.Details != 2 {
		t.Errorf("stage: %+v", s)
	}
	r.Vector = ""
	if b := Brief(c, r, 0); len(b.Stages) != 0 {
		t.Errorf("experimental report got stages: %+v", b.Stages)
	}
}
