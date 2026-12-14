package scenario

import (
	"context"
	"testing"
)

// The operator fields are prose too, and a playbook is more convincing than
// an illustration, so every safety gate must run over them. A plan step that
// narrates delivery turns the assessment back into a message.
func TestOperatorFieldsAreGated(t *testing.T) {
	bad := narrativePayload(
		"campus_request",
		"An attacker could pose as campus staff following up with Mira at mira@mira.example.",
		"An attacker posing as a teaching assistant at Universitas Orbit could approach Mira about a course, naming mira@mira.example to sound familiar.",
		"The university and email line up, so the request would feel routine.",
		[]string{"An attacker could pose as campus IT at Universitas Orbit."},
		[]string{"Check the sender domain before replying."},
		[]string{"f1", "f2"},
	)
	bad["playbook"] = []string{"Write to Mira at mira@mira.example and Mira would receive the request before the deadline."}
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{bad}})
	defer srv.Close()

	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "fake:1b"}, "Mira", scenarios(), facts())
	if len(out) != 0 {
		t.Fatalf("a playbook that narrates delivery was kept: %+v", out)
	}
	if trace.Ungrounded == 0 {
		t.Fatalf("delivery in a playbook step was not counted as ungrounded: %+v", trace)
	}
}

// A clean operator assessment reaches the report with its fields populated.
func TestOperatorFieldsReachTheNarrative(t *testing.T) {
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{narrativePayload(
		"campus_request",
		"An attacker could pose as campus staff following up with Mira at mira@mira.example.",
		"An attacker posing as a teaching assistant at Universitas Orbit could approach Mira about a course, naming mira@mira.example to sound familiar.",
		"The university and email line up, so the request would feel routine.",
		[]string{"An attacker could pose as campus IT at Universitas Orbit."},
		[]string{"Check the sender domain before replying."},
		[]string{"f1", "f2"},
	)}})
	defer srv.Close()

	out, _ := Generate(context.Background(), Config{URL: srv.URL, Model: "fake:1b"}, "Mira", scenarios(), facts())
	n, ok := out["campus_request"]
	if !ok {
		t.Fatal("clean narrative was dropped")
	}
	if n.OperatorView == "" || n.Likelihood == "" || len(n.Playbook) == 0 {
		t.Fatalf("operator fields missing: %+v", n)
	}
}
