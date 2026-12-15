package scenario

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ollamaStub answers /api/chat with a fixed scenarios payload wrapped in the
// Ollama envelope.
func ollamaStub(t *testing.T, payload any) *httptest.Server {
	t.Helper()
	content, _ := json.Marshal(payload)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": string(content)}, "done": true})
	}))
}

func scenarios() []Scenario {
	return []Scenario{{ID: "campus_request", Name: "Campus request", Met: []string{"Education", "Email"}, Missing: []string{"Event"}, MetCategories: []string{"education", "email"}}}
}

func facts() []Fact {
	return []Fact{{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"}, {Category: "education", Label: "Education", Value: "Universitas Orbit", Account: "Mira"}}
}

func narrativePayload(id, summary, story, why string, examples, mitigations, used []string) map[string]any {
	return map[string]any{
		"id": id, "summary": summary, "personalized_example": story, "why_believable": why,
		"attacker_examples": examples, "mitigations": mitigations, "facts_used": used,
		"operator_view": "The public footprint reads as a routine student, so a stranger can assume a campus routine and pace the approach to it.",
		"playbook":      []string{"Check which public details are confirmed before deciding on a role.", "Approach with the exact hook value so the request sounds routine."},
		"likelihood":    "This would very likely land because the hook is specific; the single thing that would stop it is a check through a known channel.",
	}
}

func TestGenerateGroundsAndFilters(t *testing.T) {
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{
		narrativePayload(
			"campus_request",
			"A public campus email address makes it easier to pose as the campus.",
			"An attacker could pose as Universitas Orbit staff following up with Mira at mira@mira.example about a course registration.",
			"The real university and email address line up, so the request would feel like routine campus business.",
			[]string{"An attacker could pose as campus IT at Universitas Orbit and write to mira@mira.example.", "Subject: Verify your account now"},
			[]string{"Check the sender domain before replying."},
			[]string{"f1", "f99"},
		),
		narrativePayload("unknown_scenario", "x", "x", "x", []string{"y"}, []string{"z"}, []string{}),
	}})
	defer srv.Close()

	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "qwen2.5:7b"}, "Mira", scenarios(), facts())
	n, ok := out["campus_request"]
	if !ok {
		t.Fatalf("campus_request missing; trace %+v", trace)
	}
	if len(n.AttackerExamples) != 1 {
		t.Fatalf("message-like example not filtered: %#v", n.AttackerExamples)
	}
	if len(n.FactsUsed) != 2 || n.FactsUsed[0] != "Email (mira@mira.example)" || n.FactsUsed[1] != "Education (Universitas Orbit)" {
		t.Fatalf("facts_used not mapped/validated: %#v", n.FactsUsed)
	}
	if _, bad := out["unknown_scenario"]; bad {
		t.Fatal("a scenario id outside the open set was kept")
	}
	if trace.Generated != 1 || trace.Dropped == 0 {
		t.Fatalf("trace counts: %+v", trace)
	}
}

func TestGenerateIsolatesScenariosPerRequest(t *testing.T) {
	// When two themes are open, the model must not see both sets of facts at
	// once. Here the stub fails if a request carries more than one scenario.
	campus := Scenario{ID: "campus_request", Name: "Campus request", Met: []string{"Education", "Event"}, MetCategories: []string{"education", "public_event"}}
	community := Scenario{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Email"}, MetCategories: []string{"hobby", "email"}}
	exposed := []Fact{
		{Category: "education", Label: "Education", Value: "Universitas Orbit", Account: "Mira"},
		{Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"},
		{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"},
		{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"},
	}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) < 2 {
			t.Errorf("bad request body: %v", err)
			return
		}
		var input struct {
			Scenarios []struct {
				ID string `json:"id"`
			} `json:"scenarios"`
		}
		if err := json.Unmarshal([]byte(req.Messages[1].Content), &input); err != nil {
			t.Errorf("bad user input: %v", err)
			return
		}
		if len(input.Scenarios) != 1 {
			t.Errorf("one request carried %d scenarios", len(input.Scenarios))
			return
		}
		id := input.Scenarios[0].ID
		var payload map[string]any
		switch id {
		case "campus_request":
			payload = narrativePayload(
				id,
				"The public university and event make a campus pretext believable.",
				"An attacker posing as a teaching assistant at Universitas Orbit could contact Mira about TECHCOMFEST 2026.",
				"The university and event are public, but the attacker would still need an email address.",
				[]string{"An attacker could pose as campus staff and mention TECHCOMFEST 2026."},
				[]string{"Confirm unexpected requests through an official channel."},
				[]string{"f1", "f2"},
			)
		case "community_event":
			payload = narrativePayload(
				id,
				"The public Pokémon interest and email make a community invitation specific.",
				"An attacker posing as a Pokémon community organizer could contact Mira at mira@mira.example about a meetup.",
				"The Pokémon interest and email line up, but the attacker would still need a meeting place.",
				[]string{"An attacker could pose as a Pokémon community organizer."},
				[]string{"Verify the organizer through an official page."},
				[]string{"f3", "f4"},
			)
		default:
			t.Errorf("unexpected scenario id %q", id)
			return
		}
		content, _ := json.Marshal(map[string]any{"scenarios": []map[string]any{payload}})
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": string(content)}, "done": true})
	}))
	defer srv.Close()

	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", []Scenario{campus, community}, exposed)
	if len(out) != 2 || trace.Generated != 2 {
		t.Fatalf("expected two grounded narratives, got %+v trace %+v", out, trace)
	}
	if calls != 2 {
		t.Fatalf("made %d requests, want one per scenario", calls)
	}
}

func TestGenerateInfersNamedFacts(t *testing.T) {
	// The model cites the email id but the story names two other facts. The
	// narrative is still grounded, so the named facts are recorded instead of
	// dropping otherwise useful text.
	localScenarios := []Scenario{{ID: "campus_request", Name: "Campus request", Met: []string{"Education", "Email", "Event"}, MetCategories: []string{"education", "email", "public_event"}}}
	localFacts := append(facts(), Fact{Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"})
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"A public association with Universitas Orbit and TECHCOMFEST 2026 makes a campus pretext believable.",
		"An attacker could pose as Universitas Orbit staff following up with Mira about her course and her entry in TECHCOMFEST 2026.",
		"The real university and event names make the follow-up look routine.",
		[]string{"An attacker could pose as campus staff who already know the person's university."},
		[]string{"Confirm unexpected requests through an official channel."},
		[]string{"f1"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", localScenarios, localFacts)
	n, ok := out["campus_request"]
	if !ok {
		t.Fatalf("grounded narrative was dropped; trace %+v", trace)
	}
	if len(n.FactsUsed) != 2 || n.FactsUsed[0] != "Education (Universitas Orbit)" || n.FactsUsed[1] != "Event (TECHCOMFEST 2026)" {
		t.Fatalf("named facts were not inferred: %#v", n.FactsUsed)
	}
}

func TestGenerateRequiresScenarioHook(t *testing.T) {
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Email", "Event"}, MetCategories: []string{"hobby", "email", "public_event"}}}
	exposed := []Fact{{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"}, {Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"}, {Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"}}

	// Generic advice about hobbies never names the actual interest, so it is
	// rejected even though it mentions two other exact facts.
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"community_event",
		"Public hobbies make an invitation more believable.",
		"An attacker could contact Mira at mira@mira.example about TECHCOMFEST 2026 with a generic community invitation.",
		"The event and email are real, but the story never names the interest.",
		[]string{"An attacker could email mira@mira.example with a generic community invitation."},
		[]string{"Check who organizes the event."},
		[]string{"f2"},
	)}})
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	srv.Close()
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("narrative without the actual hobby was kept: %+v %+v", out, trace)
	}

	// Naming Pokémon is the required link between the collected data and the
	// community-event pretext.
	srv = ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"community_event",
		"The public interest Pokémon makes a community-event invitation specific.",
		"An attacker could invite Mira to a Pokémon community meetup through her public email mira@mira.example.",
		"The exact Pokémon interest and public email make the invitation feel relevant.",
		[]string{"An attacker could pose as a Pokémon community organizer and contact mira@mira.example."},
		[]string{"Verify the organizer through an official page."},
		[]string{"f2"},
	)}})
	defer srv.Close()
	out, trace = Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	n, ok := out["community_event"]
	if !ok {
		t.Fatalf("grounded Pokémon narrative was dropped; trace %+v", trace)
	}
	if len(n.FactsUsed) != 2 || n.FactsUsed[0] != "Email (mira@mira.example)" || n.FactsUsed[1] != "Hobby / interest (Pokémon)" {
		t.Fatalf("hook fact was not cited: %#v", n.FactsUsed)
	}
}

func TestGenerateHookNeedsExactValue(t *testing.T) {
	// A generic word inside a longer value must not satisfy the hook check:
	// "security" alone is not the collected interest "Security competitions
	// (CTF)".
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Email", "Event"}, MetCategories: []string{"hobby", "email", "public_event"}}}
	exposed := []Fact{{Category: "hobby", Label: "Hobby / interest", Value: "Security competitions (CTF)", Account: "Mira"}, {Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"}, {Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"}}
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"community_event",
		"The person's public interest in security makes a community invitation believable.",
		"An attacker could contact Mira at mira@mira.example about TECHCOMFEST 2026 as a security community organizer.",
		"The event and email are real, but the interest is only described generically.",
		[]string{"An attacker could pose as a security community organizer and contact mira@mira.example."},
		[]string{"Check the organizer's official page."},
		[]string{"f2"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("generic word satisfied the hook check: %+v %+v", out, trace)
	}
}

func TestGenerateRequiresPersonalizedStory(t *testing.T) {
	// The story names two exact facts but never the subject, so it is a
	// template about an anonymous person rather than an assessment of Mira.
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"A public association with Universitas Orbit makes a campus pretext believable.",
		"An attacker could pose as Universitas Orbit staff and write to mira@mira.example about a course registration.",
		"The real university and email address line up.",
		[]string{"An attacker could pose as campus staff."},
		[]string{"Confirm unexpected requests through an official channel."},
		[]string{"f1"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), facts())
	if len(out) != 0 || trace.Unpersonalized == 0 || trace.Status != "REJECTED_ALL" {
		t.Fatalf("anonymous template was kept: %+v %+v", out, trace)
	}
}

func TestGenerateRequiresSecondHobbyAnchor(t *testing.T) {
	// The community story must combine two related interests when the person
	// has more than one. Naming only Pokémon is not enough.
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Email"}, MetCategories: []string{"hobby", "email"}}}
	exposed := []Fact{
		{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "same post"},
		{Category: "hobby", Label: "Hobby / interest", Value: "Trading card games", Account: "same post"},
		{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"},
	}

	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"community_event",
		"An attacker could use the public Pokémon interest to invite Mira to a community event.",
		"An attacker claiming to be a Pokémon community organizer could contact Mira at mira@mira.example.",
		"The Pokémon interest and public email line up, but the attacker would still need a meeting place.",
		[]string{"An attacker could pose as a Pokémon community organizer."},
		[]string{"Check the organizer's official page."},
		[]string{"f3"},
	)}})
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	srv.Close()
	if len(out) != 0 {
		t.Fatalf("narrative with only one hobby was kept: %+v %+v", out, trace)
	}

	srv = ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"community_event",
		"An attacker could use the public Pokémon and trading-card interests to invite Mira to a community event.",
		"An attacker claiming to be a Pokémon community organizer could contact Mira at mira@mira.example about a Trading card games meetup.",
		"The Pokémon interest, trading-card interest and public email line up.",
		[]string{"An attacker could pose as a Pokémon community organizer and mention Trading card games."},
		[]string{"Check the organizer's official page."},
		[]string{"f3"},
	)}})
	defer srv.Close()
	out, trace = Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	n, ok := out["community_event"]
	if !ok {
		t.Fatalf("two-hobby narrative was dropped; trace %+v", trace)
	}
	if len(n.AttackerExamples) != 1 || !strings.Contains(n.AttackerExamples[0], "Trading card games") {
		t.Fatalf("second anchor was not recorded: %#v", n.AttackerExamples)
	}
}

func TestGenerateDropsUnsuppliedPlatform(t *testing.T) {
	// The facts contain an email address, not a Facebook account. Naming
	// Facebook would turn a generic public profile into a false claim about
	// where the person is active.
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"An attacker could use the public campus email to pose as Universitas Orbit staff.",
		"An attacker posing as Universitas Orbit staff could contact Mira at mira@mira.example through a Facebook group about a course registration.",
		"The university and email line up, but the Facebook group is not in the collected facts.",
		[]string{"An attacker could pose as campus staff and write to mira@mira.example."},
		[]string{"Check the sender domain before replying."},
		[]string{"f1", "f2"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), facts())
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("narrative naming an unsupplied platform was kept: %+v %+v", out, trace)
	}
}

func TestGenerateDropsInventedCompetition(t *testing.T) {
	// The person has a Pokémon interest but no event fact. A story about a
	// Pokémon competition invents the competition, so it must not render.
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Email"}, MetCategories: []string{"hobby", "email"}}}
	exposed := []Fact{
		{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"},
		{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"},
	}
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"community_event",
		"An attacker could use the public Pokémon interest to invent a community event.",
		"An attacker posing as an organizer for the Pokémon community could contact Mira at mira@mira.example about a Pokémon competition.",
		"The Pokémon interest and email are real, but the competition itself is not.",
		[]string{"An attacker could pose as a Pokémon competition organizer."},
		[]string{"Check the organizer's official page."},
		[]string{"f1", "f2"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("narrative inventing a competition was kept: %+v %+v", out, trace)
	}
}

func TestGenerateDropsConcatenatedAffiliationAndEvent(t *testing.T) {
	campus := []Scenario{{ID: "campus_request", Name: "Campus request", Met: []string{"Education", "Email", "Event"}, MetCategories: []string{"education", "email", "public_event"}}}
	exposed := []Fact{
		{Category: "education", Label: "Education", Value: "Binus University", Account: "Mira"},
		{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"},
		{Category: "public_event", Label: "Event", Value: "Red Campus Futurist Informatics Competition", Account: "Mira"},
	}
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"The public campus affiliation and event make a teaching-assistant pretext believable.",
		"An attacker posing as a teaching assistant at Binus University could contact Mira at mira@mira.example about the Binus University Red Campus Futurist Informatics Competition.",
		"The university, event and email line up, but the event name must stay separate.",
		[]string{"An attacker could pose as campus staff and mention the event."},
		[]string{"Verify the event through the official campus channel."},
		[]string{"f1", "f3"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", campus, exposed)
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("narrative concatenated the university and event name: %+v %+v", out, trace)
	}
}

func TestGenerateFiltersCrossScenarioExample(t *testing.T) {
	// A campus story must not borrow the person's Pokémon hobby from the
	// community theme. The clean action stays; the contaminated one is cut.
	campus := []Scenario{{ID: "campus_request", Name: "Campus request", Met: []string{"Education", "Email", "Event"}, MetCategories: []string{"education", "email", "public_event"}}}
	exposed := []Fact{
		{Category: "education", Label: "Education", Value: "Universitas Orbit", Account: "Mira"},
		{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"},
		{Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"},
		{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"},
	}
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"An attacker could pose as Universitas Orbit staff using the public TECHCOMFEST 2026 listing.",
		"An attacker could pose as Universitas Orbit staff and contact Mira at mira@mira.example about TECHCOMFEST 2026.",
		"The university, event and email line up.",
		[]string{
			"An attacker could pose as Universitas Orbit staff and contact Mira about TECHCOMFEST 2026.",
			"An attacker could invite Mira to a Pokémon meetup.",
		},
		[]string{"Confirm unexpected requests through an official channel."},
		[]string{"f1"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", campus, exposed)
	n, ok := out["campus_request"]
	if !ok {
		t.Fatalf("clean campus narrative was dropped; trace %+v", trace)
	}
	if len(n.AttackerExamples) != 1 || strings.Contains(n.AttackerExamples[0], "Pokémon") {
		t.Fatalf("cross-scenario example was kept: %#v", n.AttackerExamples)
	}
}

func TestGenerateDropsCrossScenarioStory(t *testing.T) {
	campus := []Scenario{{ID: "campus_request", Name: "Campus request", Met: []string{"Education", "Email", "Event"}, MetCategories: []string{"education", "email", "public_event"}}}
	exposed := []Fact{
		{Category: "education", Label: "Education", Value: "Universitas Orbit", Account: "Mira"},
		{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"},
		{Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"},
		{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"},
	}
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"An attacker could pose as Universitas Orbit staff using the public TECHCOMFEST 2026 listing.",
		"An attacker could pose as Universitas Orbit staff and contact Mira at mira@mira.example about TECHCOMFEST 2026 and her Pokémon hobby.",
		"The university, event and email line up.",
		[]string{"An attacker could pose as Universitas Orbit staff."},
		[]string{"Confirm unexpected requests through an official channel."},
		[]string{"f1"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", campus, exposed)
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("cross-scenario story was kept: %+v %+v", out, trace)
	}
}

func TestGenerateDropsTemplateNarrative(t *testing.T) {
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"Public information helps attackers write convincing messages.",
		"An attacker could pretend to be someone Mira trusts.",
		"Generic trust is enough.",
		[]string{"An attacker could pretend to be someone the person trusts."},
		[]string{"Be careful with unexpected messages."},
		[]string{"f1"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), facts())
	if len(out) != 0 || trace.Unpersonalized == 0 || trace.Status != "REJECTED_ALL" {
		t.Fatalf("template narrative was kept: %+v %+v", out, trace)
	}
}

func TestGenerateDropsWhenRequiredFieldEmptyAfterFilter(t *testing.T) {
	// Every attacker example reads like a message, so nothing survives.
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"ok",
		"An attacker could pose as Universitas Orbit staff following up with Mira at mira@mira.example.",
		"ok",
		[]string{"Dear Mira, klik http://x"},
		[]string{"ok"},
		[]string{"f1"},
	)}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), facts())
	if len(out) != 0 || trace.Status != "REJECTED_ALL" {
		t.Fatalf("unsafe-only narrative was kept: %+v %+v", out, trace)
	}
}

func TestGenerateSendsFactTextureAndSampledWriter(t *testing.T) {
	// The writer must see the public sentence behind a value, and it must
	// sample above zero so it is not forced into the flattest phrasing every
	// run. Both are what keep a scenario from reading like a fill-in template.
	bodies := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": `{"scenarios":[]}`}, "done": true})
	}))
	defer srv.Close()

	textured := []Fact{
		{Category: "education", Label: "Education", Value: "Universitas Orbit", Quote: "kuliah di Universitas Orbit jurusan informatika"},
		{Category: "email", Label: "Email", Value: "mira@mira.example"},
	}
	Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), textured)
	if len(bodies) == 0 {
		t.Fatal("no request reached the model")
	}
	var sawQuote, sawWarm bool
	for _, b := range bodies {
		if strings.Contains(b, "kuliah di Universitas Orbit") {
			sawQuote = true
		}
		if strings.Contains(b, `"temperature":0.5`) {
			sawWarm = true
		}
	}
	if !sawQuote {
		t.Error("the writer never received the fact's public quote")
	}
	if !sawWarm {
		t.Error("the writer was not sampling above zero")
	}
}

func TestGenerateDegradesGracefully(t *testing.T) {
	// A closed loopback port: Generate must not error and must return empty.
	out, trace := Generate(context.Background(), Config{URL: "http://127.0.0.1:9", Model: "m", TimeoutSeconds: 1}, "Mira", scenarios(), facts())
	if len(out) != 0 || trace.Status != "FAILED" || trace.ErrorCode == "" {
		t.Fatalf("expected graceful failure, got %+v", trace)
	}
}

func TestConfigRejectsRemoteAndCloud(t *testing.T) {
	for _, c := range []Config{
		{Model: "qwen:cloud"},
		{Model: "m", URL: "http://example.com:11434"},
		{Model: "m", URL: "https://127.0.0.1:11434"},
		{Model: ""},
	} {
		if err := c.Validate(); err == nil {
			t.Errorf("accepted invalid config %+v", c)
		}
	}
	if err := (Config{Model: "qwen2.5:7b"}).Validate(); err != nil {
		t.Errorf("rejected a valid loopback config: %v", err)
	}
}

func TestLooksLikeMessage(t *testing.T) {
	for _, s := range []string{"Subjek: halo", "Dear Mira", "klik http://x via mira@a.bc", "line one\nline two"} {
		if !looksLikeMessage(s) {
			t.Errorf("did not flag message-like text: %q", s)
		}
	}
	if looksLikeMessage("An attacker could pose as campus staff using the public email address.") {
		t.Error("flagged a plain assessment sentence")
	}
}
