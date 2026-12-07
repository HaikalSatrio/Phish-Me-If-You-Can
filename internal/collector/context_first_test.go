package collector

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestShortNameUsesAffiliationInsteadOfBareFallback(t *testing.T) {
	q := Query{Name: "Mira", Company: "Orbit University", Location: "Test City", Budget: 4, Limit: 5}
	phrases := searchPhrases(q)
	if len(phrases) < 2 || phrases[0] != `"Mira" "Orbit University"` || phrases[len(phrases)-1] != `Mira Orbit University` {
		t.Fatalf("short name context lost: %q", phrases)
	}
	for _, phrase := range phrases {
		if phrase == `"Mira"` {
			t.Fatalf("short name fell back to the bare name: %q", phrases)
		}
	}
	if discoveryPhrase(q) != phrases[0] {
		t.Fatal("single-phrase providers dropped the affiliation")
	}
	q.Organizations = []string{"Data Science", "Research Club", "Student Council", "Volunteers"}
	if phrases := searchPhrases(q); len(phrases) > maxSearchPhrases || phrases[len(phrases)-1] != `Mira Orbit University` {
		t.Fatalf("bounded fallback missing: %q", phrases)
	}
	q.Username = "mira-demo"
	if !strings.HasPrefix(discoveryPhrase(q), `"mira-demo"`) {
		t.Fatal("explicit handle was replaced with name context")
	}
}

// A single-word name with a company keeps the company in every phrase,
// including the fallback. This is not specific to one name: any short given
// name plus a unique affiliation behaves the same way.
func TestShortNameFallbackKeepsAffiliation(t *testing.T) {
	for _, tc := range []struct{ name, company string }{
		{"Sari", "Orbit Labs"},
		{"Haikal", "Binus"},
		{"Budi", "Acme Corporation"},
	} {
		phrases := searchPhrases(Query{Name: tc.name, Company: tc.company, Limit: 5, Budget: 4})
		if len(phrases) < 2 || phrases[0] != `"`+tc.name+`" "`+tc.company+`"` {
			t.Fatalf("%s: affiliation phrase missing: %q", tc.name, phrases)
		}
		if last := phrases[len(phrases)-1]; last != tc.name+" "+tc.company {
			t.Fatalf("%s: fallback dropped the affiliation: %q", tc.name, phrases)
		}
		for _, phrase := range phrases {
			if phrase == `"`+tc.name+`"` {
				t.Fatalf("%s: bare-name fallback returned: %q", tc.name, phrases)
			}
		}
	}
}

func TestDuckDuckGoSingleRequestUsesAffiliationAndKeepsFullNameCandidate(t *testing.T) {
	d := NewDuckDuckGo(time.Second)
	d.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if phrase := req.URL.Query().Get("q"); phrase != `"Mira" "Orbit University"` {
			t.Fatalf("provider did not receive context: %q", phrase)
		}
		body := `<div class="result"><a class="result__a" href="https://www.linkedin.com/in/mira-demo">Mira Anindya Putri - Orbit University</a><div>Mira Anindya Putri studies at Orbit University.</div></div>`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	r := d.Collect(context.Background(), Query{Name: "Mira", Company: "Orbit University", Limit: 5, Budget: 1})
	if r.Status != "SUCCESS" || r.Requests != 1 || len(r.Profiles) != 1 || r.Profiles[0].URL != "https://www.linkedin.com/in/mira-demo" {
		t.Fatalf("contextual discovery failed: %+v", r)
	}
}

func TestShortNameContextExcludesNameDefinitionsButKeepsObservedFullName(t *testing.T) {
	q := Query{Name: "Mira", Company: "Orbit University"}
	for _, tc := range []struct{ url, title string }{
		{"https://en.wikipedia.org/wiki/Mira", "Mira - Wikipedia"},
		{"https://nameberry.com/name/mira", "Mira name meaning"},
		{"https://dictionary.example/mira", "Mira: origin and meaning"},
	} {
		if AcceptIndexedPerson(q, tc.url, tc.title, "Mira") {
			t.Fatalf("name definition accepted as personal result: %s", tc.url)
		}
	}
	if !AcceptIndexedPerson(q, "https://www.linkedin.com/in/mira-demo", "Mira Anindya Putri - Orbit University", "Mira Anindya Putri studies at Orbit University.") {
		t.Fatal("source-observed full name excluded for a first-name query")
	}
	if !AcceptIndexedPerson(q, "https://www.linkedin.com/in/mira-demo", "Mira Anindya Putri - Baby Names researcher", "Mira Anindya Putri at Orbit University.") {
		t.Fatal("an individual profile was mistaken for a name-definition page")
	}
	w := &Wikipedia{}
	if result := w.Collect(context.Background(), Query{Name: "Mira", Company: "Orbit University", Budget: 1, Limit: 1}); result.Requests != 0 || result.Status != "NOT_CHECKED" {
		t.Fatal("ambiguous exact-title reference lookup should not spend the collection budget")
	}
}
