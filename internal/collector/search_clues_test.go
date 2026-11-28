package collector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEmailClueRequiresExactMailboxInSourceText(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"Contact mira@example.org.", true}, {"<mira@example.org>", true}, {"MIRA@EXAMPLE.ORG", true},
		{"mira@example.org@other.test", false}, {"mira@example.org+other", false},
		{"other.mira@example.org", false}, {"mira+other@example.org", false}, {"mira@example.org.evil.test", false}, {"mira@example.org_other", false}, {"Mira Chen", false},
	} {
		if got := emailClueMatches("mira@example.org", tc.text); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.text, got, tc.want)
		}
	}
	q := Query{Email: "mira@example.org"}
	if AcceptIndexedPerson(q, "https://example.org/?email=mira@example.org", "Contact", "No mailbox published") {
		t.Fatal("URL query was accepted as published email evidence")
	}
	if !AcceptIndexedPerson(q, "https://example.org/contact", "Contact", "Email: mira@example.org.") {
		t.Fatal("exact source mailbox did not admit a review candidate")
	}
}

func TestEmailRemainsInEverySearchVariant(t *testing.T) {
	q := Query{Name: "Mira Elena Chen", Email: "mira@example.org", Organizations: []string{"Orbit Labs", "Cedar Community"}, Company: "Example Corp", Location: "Bandung"}
	phrases := searchPhrases(q)
	if len(phrases) == 0 || len(phrases) > maxSearchPhrases {
		t.Fatalf("unbounded or missing variants: %v", phrases)
	}
	for _, phrase := range phrases {
		if !strings.Contains(phrase, `"mira@example.org"`) {
			t.Fatalf("email constraint lost in variant: %s", phrase)
		}
	}
	if !strings.Contains(strings.Join(phrases, " "), "Orbit Labs") || !strings.Contains(discoveryPhrase(q), `"mira@example.org"`) {
		t.Fatal("organization or email not used in queries")
	}
}

func TestBiographyFallbackDoesNotDropEmailConstraint(t *testing.T) {
	index := &anchorPage{response: func(q Query) Result { return Result{Status: "EMPTY", Requests: 1} }}
	d := Discovery{providers: []Collector{index}}
	r := Result{}
	d.findBiography(context.Background(), Query{Name: "Mira Chen", Email: "mira@example.org", Organizations: []string{"Orbit Labs"}, Budget: 3, Limit: 5}, &r, map[string]int{}, map[int]bool{})
	if len(index.queries) != 1 || index.queries[0].Email != "mira@example.org" || len(index.queries[0].Organizations) != 1 || !strings.Contains(discoveryPhrase(index.queries[0]), `"mira@example.org"`) {
		t.Fatalf("biography broadened the supplied identity constraint: %+v", index.queries)
	}
}

func TestSearXNGEmailOnlyQueryFiltersAndPreservesHints(t *testing.T) {
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		queries = append(queries, req.URL.Query().Get("q"))
		json.NewEncoder(w).Encode(map[string]any{"results": []map[string]string{
			{"url": "https://profiles.example.org/mira", "title": "Mira profile", "content": "Contact: mira@example.org. Orbit Labs"},
			{"url": "https://profiles.example.org/other", "title": "Other person", "content": "Contact: other.mira@example.org"},
		}})
	}))
	defer server.Close()
	engine, err := NewSearXNG(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := engine.Collect(context.Background(), Query{Email: "mira@example.org", Organizations: []string{"Orbit Labs"}, Budget: 2, Limit: 5})
	if len(r.Profiles) != 1 || r.Profiles[0].URL != "https://profiles.example.org/mira" || r.Requests != 2 || len(queries) != 2 {
		t.Fatalf("email search did not filter or respect budget: %+v queries=%v", r, queries)
	}
	if !strings.Contains(queries[0], `"mira@example.org"`) || !strings.Contains(queries[1], `"Orbit Labs"`) {
		t.Fatalf("query hints lost: %v", queries)
	}
	if r.Profiles[0].Email != "" || r.Profiles[0].Company != "" {
		t.Fatal("query or snippet became a typed observed profile field")
	}
}
