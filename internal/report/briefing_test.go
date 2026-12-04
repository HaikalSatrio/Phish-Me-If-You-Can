package report

import (
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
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

func TestBriefingSpeaksPlainlyAndMasksContacts(t *testing.T) {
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
	if phone.Values != "0822-••••-3567" || phone.Impact != "Major" || phone.Where != "Found on 2 Facebook group posts." {
		t.Errorf("phone finding: %+v", phone)
	}
	all := ""
	for _, f := range b.Findings {
		all += f.Values + f.Why + f.Where
	}
	if strings.Contains(all, "2988") || strings.Contains(all, "082229883567") {
		t.Error("full phone number shown in the briefing")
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
	if name := b.Steps[0].Places[0].Name; name != "Minat Wa:0822-••••-3567 - Facebook" {
		t.Errorf("page title leaks the number: %q", name)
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

func TestBriefingPluralizesSeveralContacts(t *testing.T) {
	c, r := briefingCase()
	r.Attributions.Facts[2].Value = "082110000234"
	b := Brief(c, r, 0)
	if b.Findings[1].Title != "Your phone numbers" || b.Findings[1].Values != "0822-••••-3567, 0821-••••-0234" || !strings.HasPrefix(b.Steps[0].Text, "Remove your phone numbers from 2 pages") {
		t.Errorf("several numbers: %+v / %q", b.Findings[1], b.Steps[0].Text)
	}
	if got := scrub("Call 0812 3456 7890 or mail mira@example.test, room 12"); got != "Call 0812-••••-7890 or mail m•••@example.test, room 12" {
		t.Errorf("scrub = %q", got)
	}
}

func TestMasksKeepValuesRecognizable(t *testing.T) {
	for in, want := range map[string]string{"+62 822-2988-3567": "6282-••••-3567", "12345": "••••"} {
		if got := maskPhone(in); got != want {
			t.Errorf("maskPhone(%q) = %q, want %q", in, got, want)
		}
	}
	if got := maskEmail("mira@example.test"); got != "m•••@example.test" {
		t.Errorf("maskEmail = %q", got)
	}
	if got := maskIdentifier("2401234567"); got != "•••567" {
		t.Errorf("maskIdentifier = %q", got)
	}
	for score, want := range map[float64]string{10: "Low", 25: "Moderate", 49.9: "Moderate", 50: "High", 75: "Very high"} {
		if got, _ := level(score); got != want {
			t.Errorf("level(%v) = %q, want %q", score, got, want)
		}
	}
}
