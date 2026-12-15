package collector

import (
	"context"
	"strings"
	"testing"
)

func TestObservedHandlesComeFromPagesThatStateTheName(t *testing.T) {
	profiles := []Profile{
		{URL: "https://id.linkedin.com/in/nadiagnes", Facts: []Fact{{"search_title", "Nadia - BINUS University | LinkedIn"}}},
		{URL: "https://id.linkedin.com/in/nadia-putri9", Facts: []Fact{{"search_title", "Nadia Putri - BINUS University | LinkedIn"}}},
		{URL: "https://example.org/about", Facts: []Fact{{"search_title", "Nadia"}}},
		{URL: "https://www.tiktok.com/@someone_else", Facts: []Fact{{"search_title", "Nadia"}}},
	}
	got := observedHandles(Query{Name: "Nadia"}, profiles, 2)
	if len(got) != 2 || got[0].handle != "nadiagnes" || got[1].handle != "nadia-putri9" {
		t.Fatalf("unexpected handles: %+v", got)
	}
	if got[0].from != profiles[0].URL {
		t.Fatalf("handle lost its source page: %+v", got[0])
	}
	if links := observedHandles(Query{Name: "Nadia"}, profiles[2:3], 2); len(links) != 0 {
		t.Fatalf("handle taken from a page without an account route: %+v", links)
	}
}

func TestObservedHandlesPreferChosenHandlesOverGeneratedSlugs(t *testing.T) {
	profiles := []Profile{
		{URL: "https://id.linkedin.com/in/nadia-chailynn-a42551283", Facts: []Fact{{"search_title", "Nadia Chailynn - BINUS University | LinkedIn"}}},
		{URL: "https://id.linkedin.com/in/nadiagnes", Facts: []Fact{{"search_title", "Nadia - BINUS University | LinkedIn"}}},
		{URL: "https://id.linkedin.com/in/nadia-ramadhani123", Facts: []Fact{{"search_title", "Nadia Ramadhani - BINUS University | LinkedIn"}}},
	}
	got := observedHandles(Query{Name: "Nadia"}, profiles, 2)
	if len(got) != 2 || got[0].handle != "nadiagnes" || got[1].handle != "nadia-ramadhani123" {
		t.Fatalf("generated slug not deprioritized: %+v", got)
	}
}

type handleEchoProvider struct {
	handles []string
}

func (h *handleEchoProvider) Collect(_ context.Context, q Query) Result {
	if q.Username == "" {
		return Result{Status: "SUCCESS", Requests: 1}
	}
	h.handles = append(h.handles, q.Username)
	return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{{URL: "https://example.org/" + q.Username, SourceURL: "https://search.example/handle"}}}
}

func TestSearchObservedHandlesSearchesAtMostTwoHandles(t *testing.T) {
	index := &handleEchoProvider{}
	d := Discovery{providers: []Collector{index}, page: &handlePage{}}
	r := &Result{Profiles: []Profile{
		{URL: "https://id.linkedin.com/in/nadiagnes", Facts: []Fact{{"search_title", "Nadia - BINUS University | LinkedIn"}}},
		{URL: "https://id.linkedin.com/in/nadia-putri9", Facts: []Fact{{"search_title", "Nadia Putri - BINUS University | LinkedIn"}}},
		{URL: "https://id.linkedin.com/in/nadia-alysia", Facts: []Fact{{"search_title", "Nadia Alysia - BINUS University | LinkedIn"}}},
	}}
	d.searchObservedHandles(context.Background(), Query{Name: "Nadia", DiscoverAccounts: true, Budget: 20, Limit: 10}, r, map[string]bool{}, map[string]int{})
	if len(index.handles) != 2 {
		t.Fatalf("expected two handles searched, got %v", index.handles)
	}
	if index.handles[0] != "nadiagnes" || index.handles[1] != "nadia-putri9" {
		t.Fatalf("handles searched in the wrong order: %v", index.handles)
	}
}

type handleProvider struct {
	queries []Query
}

func (h *handleProvider) Collect(_ context.Context, q Query) Result {
	h.queries = append(h.queries, q)
	if q.Username == "nadiagnes" {
		return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{
			{Key: "web-linktr", URL: "https://linktr.ee/nadiagnes", SourceURL: "https://search.example/handle", Facts: []Fact{{"search_title", "Nadia | Linktree"}}},
			{Key: "web-ig", URL: "https://www.instagram.com/nadiagnes", SourceURL: "https://search.example/handle"},
		}}
	}
	return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{
		{Key: "web-li", URL: "https://id.linkedin.com/in/nadiagnes", SourceURL: "https://search.example/nadia", Facts: []Fact{{"search_title", "Nadia - BINUS University | LinkedIn"}}},
	}}
}

type handlePage struct {
	queries []Query
}

func (h *handlePage) Collect(_ context.Context, q Query) Result {
	h.queries = append(h.queries, q)
	switch {
	case strings.Contains(q.URL, "linktr.ee"):
		return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{{URL: q.URL, SourceURL: q.URL, Facts: []Fact{{"profile_links", `[{"url":"https://www.tiktok.com/@nadiagnes","reason":"explicit public account self-link; ownership unverified"},{"url":"https://www.instagram.com/nadiagnes","reason":"explicit public account self-link; ownership unverified"}]`}}}}}
	case strings.Contains(q.URL, "instagram.com"), strings.Contains(q.URL, "tiktok.com"):
		return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{{URL: q.URL, SourceURL: q.URL}}}
	}
	return Result{Status: "FAILED"}
}

func TestNameSearchFollowsTheHandleItsOwnPageCarries(t *testing.T) {
	index := &handleProvider{}
	page := &handlePage{}
	d := Discovery{providers: []Collector{index}, page: page}
	r := d.Collect(context.Background(), Query{Name: "Nadia", Company: "BINUS", DiscoverAccounts: true, Budget: 12, Limit: 6})
	if index.queries[0].Username != "" || index.queries[0].Limit > 3 {
		t.Fatalf("the index kept no review slots for published accounts: %+v", index.queries[0])
	}
	found := false
	for _, q := range index.queries {
		if q.Username == "nadiagnes" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the handle on the subject's page was not searched: %+v", index.queries)
	}
	urls := map[string]bool{}
	for _, p := range r.Profiles {
		urls[p.URL] = true
	}
	if !urls["https://www.tiktok.com/@nadiagnes"] {
		t.Fatalf("published account not reached: %+v", r.Profiles)
	}
	handled := false
	for _, step := range r.Research {
		if step.Action == "search_handle" && step.Query == "nadiagnes" && step.FromURL == "https://id.linkedin.com/in/nadiagnes" {
			handled = true
		}
	}
	if !handled {
		t.Fatalf("handle research not recorded: %+v", r.Research)
	}
}

func TestHandleResearchNeedsTheAccountOptIn(t *testing.T) {
	index := &handleProvider{}
	page := &handlePage{}
	d := Discovery{providers: []Collector{index}, page: page}
	d.Collect(context.Background(), Query{Name: "Nadia", Company: "BINUS", Budget: 12, Limit: 6})
	for _, q := range index.queries {
		if q.Username != "" {
			t.Fatalf("handle searched without opting in: %+v", q)
		}
	}
}
