package collector

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSearXNGConfigurationAndPublicResults(t *testing.T) {
	for _, raw := range []string{"", "file:///tmp/search", "http://10.0.0.1", "https://user:pass@example.org", "https://example.org/?key=secret", "http://example.org", "https://example.org/#fragment"} {
		if _, err := NewSearXNG(raw, time.Second); err == nil {
			t.Fatalf("invalid service accepted: %s", raw)
		}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/search" || req.URL.Query().Get("format") != "json" || strings.Contains(req.URL.Query().Get("q"), "Jakarta") {
			t.Error("invalid search query")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results":[{"url":"http://127.0.0.1/private","title":"Anton"},{"url":"https://example.org/anton","title":"Anton","content":"Developer"},{"url":"https://example.org/anton","title":"Anton"},{"url":"https://example.org/other","title":"Someone else"}],"unresponsive_engines":[["example","timeout"]]}`))
	}))
	defer s.Close()
	c, err := NewSearXNG(s.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Anton", Location: "Jakarta", Limit: 5, Budget: 1})
	if r.Status != "SUCCESS" || len(r.Profiles) != 1 || r.Requests != 1 || !strings.Contains(r.Events[0].Detail, "1 upstream") {
		t.Fatalf("unexpected results: %+v", r)
	}
	if _, err := cleanURL(s.URL); err == nil {
		t.Fatal("local service exception leaked into page fetching")
	}
}

func TestSearXNGFailureAndRedirect(t *testing.T) {
	for _, code := range []int{200, 302, 403, 429} {
		c, err := NewSearXNG("http://127.0.0.1:8888", time.Second)
		if err != nil {
			t.Fatal(err)
		}
		c.client = mockClient(`<html>Not JSON</html>`, "text/html", code)
		r := c.Collect(context.Background(), Query{Name: "Anton", Budget: 1, Limit: 5})
		want := "FAILED"
		if code == 403 || code == 429 {
			want = "BLOCKED"
		}
		if r.Status != want || len(r.Profiles) != 0 {
			t.Fatalf("invalid service response accepted: %+v", r)
		}
	}
	requests := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests++
		http.Redirect(w, req, "/elsewhere", http.StatusFound)
	}))
	defer s.Close()
	c, _ := NewSearXNG(s.URL, time.Second)
	r := c.Collect(context.Background(), Query{Name: "Anton", Budget: 3, Limit: 5})
	if requests != 1 || r.Status != "FAILED" {
		t.Fatal("service redirect followed")
	}
}

func TestDiscoveryDefaultsToLocalServiceAndReplacesOverride(t *testing.T) {
	d, err := NewConfiguredDiscovery(time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.providers) != 4 || d.providers[0].(*SearXNG).endpoint != "http://127.0.0.1:8888/search" {
		t.Fatal("local service missing from defaults")
	}
	d, err = NewConfiguredDiscovery(time.Second, "https://search.example.org/base")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.providers) != 4 || d.providers[0].(*SearXNG).endpoint != "https://search.example.org/base/search" {
		t.Fatal("override duplicated the local service")
	}
	d, err = NewConfiguredDiscoveryWithOptions(time.Second, "", SearXNGOptions{Pages: 2, Language: "id-ID", SafeSearch: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := d.providers[0].(*SearXNG).opts; got.Pages != 2 || got.Language != "id-ID" || got.SafeSearch != 1 {
		t.Fatalf("configured options were not applied: %+v", got)
	}
}

func TestSearXNGRejectsInvalidSearchOptions(t *testing.T) {
	for _, opts := range []SearXNGOptions{
		{Pages: 4},
		{SafeSearch: 3},
		{TimeRange: "hour"},
		{Language: "id ID"},
		{Engines: []string{"google,bing"}},
	} {
		if _, err := NewSearXNGWithOptions("http://127.0.0.1:8888", time.Second, opts); err == nil {
			t.Fatalf("invalid search options accepted: %+v", opts)
		}
	}
}

func TestSearchPhrasesPrioritizeIdentity(t *testing.T) {
	q := Query{Name: "Anton Test", Username: "antont", Company: "Example Corp", Location: "Jakarta"}
	phrases := searchPhrases(q)
	if len(phrases) != 4 || phrases[0] != `"antont"` {
		t.Fatalf("unexpected primary phrase: %q", phrases)
	}
	for _, hint := range []string{"Example Corp", "Jakarta"} {
		if strings.Contains(phrases[0], hint) {
			t.Fatalf("optional hint %q restricted the primary query", hint)
		}
	}
	if !strings.Contains(phrases[1], "Anton Test") || !strings.Contains(phrases[2], "Example Corp") || !strings.Contains(phrases[3], "Jakarta") {
		t.Fatalf("hint variants missing: %q", phrases)
	}
	for _, phrase := range phrases {
		if !strings.Contains(phrase, `"antont"`) || strings.Contains(phrase, " OR ") {
			t.Fatalf("username clue was broadened: %q", phrases)
		}
	}
	if got := searchPhrases(Query{Name: "Anton Test"}); len(got) != 1 || got[0] != `"Anton Test"` {
		t.Fatalf("name-only phrase failed: %q", got)
	}
	if got := searchPhrases(Query{Username: "antont"}); len(got) != 1 || got[0] != `"antont"` {
		t.Fatalf("username fallback failed: %q", got)
	}
	if len(searchPhrases(Query{})) != 0 {
		t.Fatal("empty identity produced a query")
	}
}

func TestSearXNGQueryExpansionAndParameters(t *testing.T) {
	var queries []url.Values
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		queries = append(queries, req.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results":[{"url":"https://example.org/anton","title":"Anton Test","content":"Developer"}],"unresponsive_engines":[]}`))
	}))
	defer s.Close()
	c, err := NewSearXNGWithOptions(s.URL, time.Second, SearXNGOptions{Language: "id-ID", Engines: []string{"google", "bing"}, TimeRange: "month", Pages: 2})
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Anton Test", Company: "Example Corp", Budget: 4, Limit: 5})
	if r.Status != "SUCCESS" || r.Requests != 4 || len(r.Profiles) != 1 {
		t.Fatalf("unexpected expansion result: %+v", r)
	}
	if len(queries) != 4 {
		t.Fatalf("unexpected request count: %d", len(queries))
	}
	first, second, third, fourth := queries[0], queries[1], queries[2], queries[3]
	if first.Has("categories") {
		t.Fatalf("explicit engines must not expand to the general category: %v", first)
	}
	if first.Get("q") != `"Anton Test"` || first.Get("pageno") != "" || first.Get("language") != "id-ID" || first.Get("engines") != "google,bing" || first.Get("time_range") != "month" || first.Get("safesearch") != "0" {
		t.Fatalf("search parameters missing: %v", first)
	}
	if second.Get("pageno") != "2" {
		t.Fatalf("pagination missing: %v", second)
	}
	if !strings.Contains(third.Get("q"), "Example Corp") || third.Get("pageno") != "" || fourth.Get("pageno") != "2" {
		t.Fatalf("expanded phrase or pagination missing: %v %v", third, fourth)
	}
}

func TestSearXNGHintPhraseRunsAfterBroadPhraseFillsCandidateCap(t *testing.T) {
	var queries []string
	target := "https://example.org/anton-test"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		query := req.URL.Query().Get("q")
		queries = append(queries, query)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(query, "Example Corp") {
			fmt.Fprintf(w, `{"results":[{"url":%q,"title":"Anton Test Test - Security Student at Example Corp","content":"Security"}],"unresponsive_engines":[]}`, target)
			return
		}
		results := make([]string, 0, 8)
		for i := 0; i < 8; i++ {
			results = append(results, fmt.Sprintf(`{"url":"https://example.org/anton-%d","title":"Anton Test Person %d","content":"Public profile"}`, i, i))
		}
		fmt.Fprintf(w, `{"results":[%s],"unresponsive_engines":[]}`, strings.Join(results, ","))
	}))
	defer s.Close()
	c, err := NewSearXNG(s.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Anton Test", Company: "Example Corp", Budget: 2, Limit: 4})
	if len(queries) != 2 || !strings.Contains(queries[1], "Example Corp") {
		t.Fatalf("company phrase was not requested after a full primary phrase: %q", queries)
	}
	if len(r.Profiles) == 0 || r.Profiles[0].URL != target {
		t.Fatalf("company-scoped target was not ranked first: %+v", r.Profiles)
	}
}

func TestSearXNGHintPhraseRunsAfterUpstreamFailure(t *testing.T) {
	var queries []string
	target := "https://example.org/mira-orbit"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		query := req.URL.Query().Get("q")
		queries = append(queries, query)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(query, "Orbit") {
			fmt.Fprintf(w, `{"results":[{"url":%q,"title":"Mira Example - Orbit University","content":"Lecturer"}],"unresponsive_engines":[]}`, target)
			return
		}
		w.Write([]byte(`{"results":[],"unresponsive_engines":[["brave","Suspended: too many requests"],["google cse","timeout"]]}`))
	}))
	defer s.Close()
	c, err := NewSearXNG(s.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Mira Example", Company: "Orbit", Budget: 2, Limit: 4})
	if len(queries) != 2 || !strings.Contains(queries[1], "Orbit") {
		t.Fatalf("company phrase was not requested after an upstream failure: %q", queries)
	}
	if r.Status != "SUCCESS" || len(r.Profiles) == 0 || r.Profiles[0].URL != target {
		t.Fatalf("company-scoped target was not retained: %+v", r)
	}
}

func TestSearXNGRetriesPhraseAfterUpstreamTimeout(t *testing.T) {
	var queries []string
	calls := 0
	target := "https://id.linkedin.com/in/sari-putri-1a2b3c"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		queries = append(queries, req.URL.Query().Get("q"))
		calls++
		w.Header().Set("Content-Type", "application/json")
		// The first attempt for the only phrase loses its engine to a timeout;
		// the deferred retry of the same phrase reaches it.
		if calls == 1 {
			w.Write([]byte(`{"results":[],"unresponsive_engines":[["yahoo","timeout"]]}`))
			return
		}
		fmt.Fprintf(w, `{"results":[{"url":%q,"title":"Sari Putri - Orbit Labs","content":"Engineer at Orbit Labs"}],"unresponsive_engines":[]}`, target)
	}))
	defer s.Close()
	c, err := NewSearXNG(s.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Sari", Budget: 2, Limit: 4})
	if r.Status != "SUCCESS" || len(r.Profiles) != 1 || r.Profiles[0].URL != target {
		t.Fatalf("timed-out phrase was not retried: %+v queries=%q", r, queries)
	}
	if len(queries) != 2 || queries[0] != queries[1] {
		t.Fatalf("the same phrase was not retried exactly once: %q", queries)
	}
	// The retry is bounded: a phrase whose engine stays down is tried once more
	// and then left alone.
	queries = nil
	calls = 0
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		queries = append(queries, req.URL.Query().Get("q"))
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results":[],"unresponsive_engines":[["yahoo","timeout"]]}`))
	}))
	defer down.Close()
	c, _ = NewSearXNG(down.URL, time.Second)
	r = c.Collect(context.Background(), Query{Name: "Sari", Budget: 3, Limit: 4})
	if r.Status != "FAILED" || calls != 2 {
		t.Fatalf("upstream retry not bounded to one per phrase: status=%s calls=%d queries=%q", r.Status, calls, queries)
	}
}

// TestSearXNGRetriesTimedOutPhraseWhenOtherEngineAnswered covers the real
// regression: one engine (e.g. google cse) answers with unrelated namesakes
// while the only engine that lists the subject (yahoo) times out. The phrase
// added no relevant hit, so it still deserves the deferred retry instead of
// being treated as answered.
func TestSearXNGRetriesTimedOutPhraseWhenOtherEngineAnswered(t *testing.T) {
	var queries []string
	calls := 0
	target := "https://id.linkedin.com/in/sari-putri-1a2b3c"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		queries = append(queries, req.URL.Query().Get("q"))
		calls++
		w.Header().Set("Content-Type", "application/json")
		// The first attempt returns an unrelated namesake from another engine
		// while the subject's only engine times out. The namesake passes the
		// name check, so the phrase does add a profile before the retry.
		if calls == 1 {
			w.Write([]byte(`{"results":[{"url":"https://example.org/sari-wulandari","title":"Sari Wulandari - Other Corp","content":"Manager at Other Corp"}],"unresponsive_engines":[["yahoo","timeout"]]}`))
			return
		}
		fmt.Fprintf(w, `{"results":[{"url":%q,"title":"Sari Putri - Orbit Labs","content":"Engineer at Orbit Labs"}],"unresponsive_engines":[]}`, target)
	}))
	defer s.Close()
	c, err := NewSearXNG(s.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Sari", Budget: 2, Limit: 4})
	if r.Status != "SUCCESS" || len(r.Profiles) != 2 {
		t.Fatalf("timed-out phrase was not retried after a generic answer: %+v queries=%q", r, queries)
	}
	found := false
	for _, p := range r.Profiles {
		if p.URL == target {
			found = true
		}
	}
	if !found {
		t.Fatalf("retry did not surface the subject: %+v", r.Profiles)
	}
	if len(queries) != 2 || queries[0] != queries[1] {
		t.Fatalf("the same phrase was not retried exactly once: %q", queries)
	}
}

func TestSearXNGCloakedLinksFailVisibly(t *testing.T) {
	for _, body := range []string{
		`{"results":[{"url":"http:///go/v1/encrypted","title":"Mira Example"},{"url":"http:///go/v1/other","title":"Mira Example"}],"unresponsive_engines":[]}`,
		`{"results":[{"url":"http://go/v1/encrypted","title":"Mira Example"}],"unresponsive_engines":[]}`,
	} {
		s, _ := NewSearXNG("http://127.0.0.1:8888", time.Second)
		s.client = mockClient(body, "application/json", 200)
		r := s.Collect(context.Background(), Query{Name: "Mira", Budget: 2, Limit: 5})
		if r.Status != "FAILED" || len(r.Profiles) != 0 || len(r.Events) == 0 {
			t.Fatalf("cloaked link silently emptied the search: %+v", r)
		}
		found := false
		for _, event := range r.Events {
			if strings.Contains(event.Detail, "without a host") && strings.Contains(event.Detail, "cloaking") {
				found = true
			}
		}
		if !found {
			t.Fatalf("cloaked links were not reported: %+v", r.Events)
		}
	}
}

func TestSearXNGRetriesEachPhraseWithoutQuotes(t *testing.T) {
	var queries []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		query := req.URL.Query().Get("q")
		queries = append(queries, query)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(query, `"`) {
			w.Write([]byte(`{"results":[],"unresponsive_engines":[]}`))
			return
		}
		w.Write([]byte(`{"results":[{"url":"https://example.org/mira","title":"Mira Example","content":"Engineer"}],"unresponsive_engines":[]}`))
	}))
	defer s.Close()
	c, err := NewSearXNG(s.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Mira Example", Company: "Orbit University", Role: "Data Science Student", Focused: true, Budget: 6, Limit: 5})
	if r.Status != "SUCCESS" || len(r.Profiles) != 1 {
		t.Fatalf("role phrases did not recover a profile: %+v", r)
	}
	want := "Mira Example Orbit University Data Science Student"
	found := false
	for _, query := range queries {
		if query == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("company-and-role phrase was not retried without quotes: %q", queries)
	}
}

func TestSearXNGRetriesQuotedPhraseWithoutQuotes(t *testing.T) {
	var queries []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		query := req.URL.Query().Get("q")
		queries = append(queries, query)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(query, `"`) {
			w.Write([]byte(`{"results":[],"unresponsive_engines":[]}`))
			return
		}
		w.Write([]byte(`{"results":[{"url":"https://example.org/mira-example","title":"Mira Example","content":"Engineer"}],"unresponsive_engines":[]}`))
	}))
	defer s.Close()
	c, err := NewSearXNG(s.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Collect(context.Background(), Query{Name: "Mira Example", Budget: 4, Limit: 5})
	if r.Status != "SUCCESS" || len(r.Profiles) != 1 || r.Requests != 2 {
		t.Fatalf("unquoted retry did not recover the result: %+v", r)
	}
	if len(queries) != 2 || queries[0] != `"Mira Example"` || queries[1] != "Mira Example" {
		t.Fatalf("unexpected retry queries: %q", queries)
	}
}

func TestSearXNGEngineSuspensionDoesNotBlockWholeService(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.Write([]byte(`{"results":[],"unresponsive_engines":[["brave","Suspended: too many requests"]]}`))
		} else {
			w.Write([]byte(`{"results":[{"url":"https://example.org/anton","title":"Anton Test"}],"unresponsive_engines":[]}`))
		}
	}))
	defer s.Close()
	c, _ := NewSearXNGWithOptions(s.URL, time.Second, SearXNGOptions{Engines: []string{"bing", "brave"}})
	opts := &AccessOptions{StateDir: t.TempDir()}
	q := Query{Name: "Anton Test", Budget: 1, Limit: 5}
	first := c.Collect(WithAccess(context.Background(), opts, 1), q)
	second := c.Collect(WithAccess(context.Background(), opts, 1), q)
	if first.Status != "FAILED" || second.Status != "SUCCESS" || calls != 2 {
		t.Fatalf("service incorrectly blocked: %s %s calls=%d", first.Status, second.Status, calls)
	}
}
