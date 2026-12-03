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
	return []Scenario{{ID: "campus_request", Name: "Campus request", Met: []string{"Education", "Email"}, Missing: []string{"Event"}}}
}

func facts() []Fact {
	return []Fact{{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"}, {Category: "education", Label: "Education", Value: "Universitas Orbit", Account: "Mira"}}
}

func TestGenerateGroundsAndFilters(t *testing.T) {
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{
		{
			"id":                "campus_request",
			"summary":           "Email kampus yang publik memudahkan penyamaran sebagai pihak kampus.",
			"attacker_examples": []string{"Penyerang menyamar sebagai IT kampus lewat email Universitas Orbit.", "Subjek: Verifikasi akun Anda sekarang"},
			"mitigations":       []string{"Verifikasi domain pengirim sebelum membalas."},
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
	if len(n.FactsUsed) != 1 || n.FactsUsed[0] != "Email (mira@mira.example)" {
		t.Fatalf("facts_used not mapped/validated: %#v", n.FactsUsed)
	}
	if _, bad := out["unknown_scenario"]; bad {
		t.Fatal("a scenario id outside the open set was kept")
	}
	if trace.Generated != 1 || trace.Dropped == 0 {
		t.Fatalf("trace counts: %+v", trace)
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
	if looksLikeMessage("Penyerang menyamar sebagai pihak kampus lewat email publik.") {
		t.Error("flagged a plain assessment sentence")
	}
}
