package scenario

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestGenerateGroundsAndFilters(t *testing.T) {
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{
		{
			"id":                "campus_request",
			"summary":           "A public campus email address makes it easier to pose as the campus.",
			"attacker_examples": []string{"An attacker could pose as campus IT at Universitas Orbit and write to mira@mira.example.", "Subject: Verify your account now"},
			"mitigations":       []string{"Check the sender domain before replying."},
			"facts_used":        []string{"f1", "f99"},
		},
		{"id": "unknown_scenario", "summary": "x", "attacker_examples": []string{"y"}, "mitigations": []string{"z"}, "facts_used": []string{}},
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

func TestGenerateInfersNamedFact(t *testing.T) {
	// The model cites the email id but only names the university. The
	// narrative is still grounded, so the named fact is recorded instead of
	// dropping otherwise useful text.
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{{
		"id": "campus_request", "summary": "A public association with Universitas Orbit makes a campus pretext believable.",
		"attacker_examples": []string{"An attacker could pose as campus staff who already know the person's university."},
		"mitigations":       []string{"Confirm unexpected requests through an official channel."}, "facts_used": []string{"f1"},
	}}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), facts())
	n, ok := out["campus_request"]
	if !ok {
		t.Fatalf("grounded narrative was dropped; trace %+v", trace)
	}
	if len(n.FactsUsed) != 1 || n.FactsUsed[0] != "Education (Universitas Orbit)" {
		t.Fatalf("named fact was not inferred: %#v", n.FactsUsed)
	}
}

func TestGenerateRequiresScenarioHook(t *testing.T) {
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Email"}, MetCategories: []string{"hobby", "email"}}}
	exposed := []Fact{{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"}, {Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"}}

	// Generic advice about hobbies never names the actual interest, so it is
	// rejected even though it mentions the public email.
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{{
		"id": "community_event", "summary": "Public hobbies make an invitation more believable.",
		"attacker_examples": []string{"An attacker could email mira@mira.example with a generic community invitation."},
		"mitigations":       []string{"Check who organizes the event."}, "facts_used": []string{"f2"},
	}}})
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	srv.Close()
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("narrative without the actual hobby was kept: %+v %+v", out, trace)
	}

	// Naming Pokémon is the required link between the collected data and the
	// community-event pretext.
	srv = ollamaStub(t, map[string]any{"scenarios": []map[string]any{{
		"id": "community_event", "summary": "The public interest Pokémon makes a community-event invitation specific.",
		"attacker_examples": []string{"An attacker could pose as a Pokémon community organizer and contact mira@mira.example."},
		"mitigations":       []string{"Verify the organizer through an official page."}, "facts_used": []string{"f2"},
	}}})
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
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Email"}, MetCategories: []string{"hobby", "email"}}}
	exposed := []Fact{{Category: "hobby", Label: "Hobby / interest", Value: "Security competitions (CTF)", Account: "Mira"}, {Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"}}
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{{
		"id": "community_event", "summary": "The person's public interest in security makes a community invitation believable.",
		"attacker_examples": []string{"An attacker could pose as a security community organizer and contact mira@mira.example."},
		"mitigations":       []string{"Check the organizer's official page."}, "facts_used": []string{"f2"},
	}}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("generic word satisfied the hook check: %+v %+v", out, trace)
	}
}

func TestGenerateDropsUngroundedNarrative(t *testing.T) {
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{{
		"id": "campus_request", "summary": "Public information helps attackers write convincing messages.",
		"attacker_examples": []string{"An attacker could pretend to be someone the person trusts."},
		"mitigations":       []string{"Be careful with unexpected messages."}, "facts_used": []string{"f1"},
	}}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), facts())
	if len(out) != 0 || trace.Ungrounded == 0 || trace.Status != "REJECTED_ALL" {
		t.Fatalf("generic narrative was kept: %+v %+v", out, trace)
	}
}

func TestGenerateDropsWhenRequiredFieldEmptyAfterFilter(t *testing.T) {
	// Every attacker example reads like a message, so nothing survives.
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{{
		"id": "campus_request", "summary": "ok",
		"attacker_examples": []string{"Dear Mira, klik http://x"}, "mitigations": []string{"ok"}, "facts_used": []string{"f1"},
	}}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", scenarios(), facts())
	if len(out) != 0 || trace.Status != "REJECTED_ALL" {
		t.Fatalf("unsafe-only narrative was kept: %+v %+v", out, trace)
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
