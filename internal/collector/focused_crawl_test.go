package collector

import (
	"context"
	"strings"
	"testing"
)

func TestFocusedCrawlExpandsRelevantNavigationAndRecordsRemainingPages(t *testing.T) {
	for _, budget := range []int{3, 10} {
		visited := map[string]int{}
		seed := "https://portfolio.example/"
		links := []string{seed + "education", seed + "experience", seed + "projects/a", seed + "projects/b", seed + "contact", seed + "awards"}
		handles := 0
		page := &anchorPage{response: func(q Query) Result {
			if strings.HasPrefix(q.URL, "https://www.instagram.com/") {
				// Handles built from the name get what the pages left.
				handles++
				return Result{Status: "SUCCESS", Requests: 1, Access: answered}
			}
			visited[q.URL]++
			p := Profile{URL: q.URL}
			if q.URL == seed {
				p.Facts = []Fact{{Type: "page_links", Value: strings.Join(append(links, seed+"logout", "https://unrelated.example/about"), "\n")}}
			}
			return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{p}}
		}}
		d := Discovery{page: page}
		r := d.Collect(context.Background(), Query{Name: "Mira Anindya Putri", URL: seed, Focused: true, Budget: budget, Limit: 2})
		if budget == 3 && handles != 0 || budget == 10 && handles != maxHandleChecks {
			t.Fatalf("handle checks did not wait for the seed's pages: %d", handles)
		}
		if r.Requests > budget || visited[seed+"logout"] > 0 || visited["https://unrelated.example/about"] > 0 {
			t.Fatalf("crawl left scope or exceeded budget: %v %+v", visited, r)
		}
		pending := 0
		for _, step := range r.Research {
			if step.Action == "pending_page" {
				pending++
			}
		}
		if budget == 10 && (len(visited) != 7 || pending != 0) {
			t.Fatalf("accessible relevant pages omitted: %v %+v", visited, r.Research)
		}
		if budget == 3 && (len(visited) != 3 || pending != 4) {
			t.Fatalf("unvisited pages not retained: %v %+v", visited, r.Research)
		}
		for _, times := range visited {
			if times != 1 {
				t.Fatal("page fetched repeatedly")
			}
		}
	}
}
