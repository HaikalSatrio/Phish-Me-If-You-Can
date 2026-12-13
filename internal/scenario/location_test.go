package scenario

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClaimsSubjectLocation(t *testing.T) {
	facts := map[string]Fact{
		"f1": {Category: "location", Label: "Location", Value: "Bekasi"},
		"f2": {Category: "hobby", Label: "Hobby", Value: "CTF"},
	}
	ids := []string{"f1", "f2"}
	const subject = "Haikal Satrio Dewandaru"
	cases := []struct {
		name string
		text string
		want bool
	}{
		// Real narrator output that reached a report before this gate.
		{"approach at city", "An attacker could approach Haikal at Bekasi, claiming to be a courier with a parcel.", true},
		{"lives in city", "Haikal Satrio Dewandaru lives in Bekasi and plays CTF.", true},
		{"short name from", "Haikal is from Bekasi, so a local message feels familiar.", true},
		// An attacker's own origin is not a claim about the subject, and a
		// place an attacker could mention is the correct, allowed framing.
		{"attacker from city", "An attacker from Bekasi could approach Haikal Satrio Dewandaru about a parcel.", false},
		{"attacker could name place", "An attacker could mention Bekasi to sound familiar to Haikal Satrio Dewandaru.", false},
		{"no location fact", "An attacker could approach Haikal Satrio Dewandaru about CTF.", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := claimsSubjectLocation(c.text, subject, ids, facts); got != c.want {
				t.Fatalf("claimsSubjectLocation(%q) = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

// A scenario whose required hook is not public is never sent to the model.
// Before this, a person with only a city and a message channel got a
// personal-trust story about "someone from Bekasi".
func TestGenerateSkipsScenariosWithoutTheirHook(t *testing.T) {
	calls := 0
	srv := ollamaStubWith(t, func() any {
		calls++
		return map[string]any{"scenarios": []map[string]any{}}
	})
	defer srv.Close()

	onlyLocation := []Scenario{
		{ID: "personal_trust_request", Name: "Message from someone close", Met: []string{"Location"}, MetCategories: []string{"location", "direct_message"}},
	}
	exposed := []Fact{{Category: "location", Label: "Location", Value: "Bekasi", Account: "Mira"}}
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "fake:1b"}, "Mira", onlyLocation, exposed)
	if calls != 0 {
		t.Fatalf("a hookless scenario still reached the model (%d calls)", calls)
	}
	if len(out) != 0 || trace.Skipped != 1 {
		t.Fatalf("hookless scenario was not skipped: out=%v trace=%+v", out, trace)
	}
	if trace.Status != "EMPTY" {
		t.Fatalf("status %q, want EMPTY", trace.Status)
	}
}

// A scenario that does have its hook is still narrated.
func TestGenerateKeepsScenariosWithTheirHook(t *testing.T) {
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{
		narrativePayload(
			"personal_trust_request",
			"Someone close to Mira is named publicly, so an attacker could pretend to be that person.",
			"An attacker pretending to be Rina, who appears among Mira's public contacts, could approach Mira about a favour.",
			"The name Rina is public and close to Mira, so the request would feel personal.",
			[]string{"An attacker could pose as Rina and ask Mira for help."},
			[]string{"Check with Rina through a number you already know."},
			[]string{"f1", "f2"},
		),
	}})
	defer srv.Close()

	s := []Scenario{{ID: "personal_trust_request", Name: "Message from someone close", Met: []string{"Personal relationship"}, MetCategories: []string{"personal_relationship", "direct_message"}}}
	exposed := []Fact{
		{Category: "personal_relationship", Label: "Personal relationship", Value: "Rina", Account: "Mira"},
		{Category: "email", Label: "Email", Value: "mira@mira.example", Account: "Mira"},
	}
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "fake:1b"}, "Mira", s, exposed)
	if _, ok := out["personal_trust_request"]; !ok {
		t.Fatalf("scenario with its hook was dropped: %+v", trace)
	}
}

// ollamaStubWith answers /api/chat with a payload decided per request.
func ollamaStubWith(t *testing.T, payload func() any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, _ := json.Marshal(payload())
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": string(content)}, "done": true})
	}))
}
