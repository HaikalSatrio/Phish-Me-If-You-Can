package collector

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPublicAccountRoutesRejectPostsAuthAndSpoofedHosts(t *testing.T) {
	for _, raw := range []string{
		"https://instagram.com/mira_alt/?utm_source=profile", "https://github.com/mira-test", "https://dev.to/mira_test",
		"https://id.linkedin.com/in/mira-chen", "https://facebook.com/mira.chen", "https://twitter.com/mira_alt",
		"https://tiktok.com/@mira_alt", "https://youtube.com/@mira_alt", "https://threads.net/@mira_alt",
		"https://reddit.com/user/mira_alt", "https://bsky.app/profile/mira.example", "https://pinterest.com/mira_alt",
	} {
		clue, canonical, ok := publicAccountRoute(raw)
		if !ok || clue.Username == "" || canonical == "" {
			t.Fatalf("profile route not recognized: %s", raw)
		}
	}
	for _, raw := range []string{
		"https://instagram.com/p/123", "https://instagram.com/reel/123", "https://instagram.com/accounts/login/",
		"https://instagram.com/explore", "https://instagram.com/mira_alt?next=https://evil.test/", "https://instagram.com.evil.test/mira_alt",
		"https://api.instagram.com/mira_alt", "https://api.github.com/mira-test", "https://github.com/mira-test/project",
		"https://linkedin.com/company/orbit", "https://linkedin.com/in/mira/posts", "https://youtube.com/watch?v=123",
		"https://tiktok.com/@mira/video/123", "http://instagram.com/mira_alt", "https://user:pass@instagram.com/mira_alt",
		"http://127.0.0.1/profile", "https://reddit.com/r/mira", "https://x.com/login", "https://instagram.com/mira%2falt",
		"https://instagram.com:80/mira", "https://instagram.com/mira?bad=%zz",
	} {
		if _, _, ok := publicAccountRoute(raw); ok {
			t.Fatalf("non-profile route accepted: %s", raw)
		}
	}
}

func TestRedirectedAccountCannotChangeThePublishedOwner(t *testing.T) {
	page := &anchorPage{response: func(q Query) Result {
		if strings.Contains(q.URL, "mira.example") {
			return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{{URL: q.URL, SourceURL: q.URL, Facts: []Fact{{"profile_links", `[{"url":"https://instagram.com/mira_alt","reason":"explicit public account self-link; ownership unverified"}]`}}}}}
		}
		return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{{URL: "https://instagram.com/other_owner", SourceURL: q.URL}}}
	}}
	d := Discovery{page: page}
	r := d.Collect(context.Background(), Query{URL: "https://mira.example/", DiscoverAccounts: true, Budget: 2, Limit: 5})
	if len(r.Profiles) != 1 || r.Requests != 2 || len(r.Research) != 1 || r.Research[0].Status != "BLOCKED" {
		t.Fatalf("changed owner retained after redirect: %+v", r)
	}
}

func TestCancelledLinkedDiscoveryDoesNotFetch(t *testing.T) {
	page := &anchorPage{response: func(q Query) Result { t.Fatal("cancelled discovery fetched a page"); return Result{} }}
	d := Discovery{page: page}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := d.Collect(ctx, Query{URL: "https://mira.example/", DiscoverAccounts: true, Budget: 3, Limit: 5})
	if r.Requests != 0 || len(page.queries) != 0 {
		t.Fatal("cancelled discovery consumed requests")
	}
}

func TestRelMeAccountTraversalAlsoRequiresOptIn(t *testing.T) {
	seed := Profile{URL: "https://mira.example/", Facts: []Fact{{"profile_links", `[{"url":"https://instagram.com/mira_alt","reason":"profile self-link (ownership not verified)"}]`}}}
	if _, _, ok := nextResearchLink([]Profile{seed}, map[string]bool{}, false); ok {
		t.Fatal("legacy rel=me link bypassed discovery opt-in")
	}
	if _, _, ok := nextResearchLink([]Profile{seed}, map[string]bool{}, true); !ok {
		t.Fatal("explicit opt-in did not permit the self-link")
	}
}

func TestAccountSelfLinksAreOptInAndExcludeUnrelatedMarkup(t *testing.T) {
	body := `<title>Mira Chen</title><main><h1>Mira Chen</h1><a href="https://instagram.com/mira_alt">My Instagram</a><a href="https://instagram.com/friend">@friend</a><a href="https://instagram.com/p/123">My Instagram</a><span hidden><a href="https://x.com/hidden">My X</a></span><nav><a href="https://x.com/navigation">My X</a></nav></main><footer><a href="https://facebook.com/footer">My Facebook</a></footer>`
	for _, enabled := range []bool{false, true} {
		page := NewPage(time.Second)
		page.client = mockClient(body, "text/html", 200)
		r := page.Collect(context.Background(), Query{URL: "https://mira.example/", Budget: 1, DiscoverAccounts: enabled})
		if len(r.Profiles) != 1 {
			t.Fatalf("page missing: %+v", r)
		}
		links := researchLinks(r.Profiles[0])
		if !enabled && len(links) != 0 {
			t.Fatalf("account discovery was not opt-in: %+v", links)
		}
		if enabled && (len(links) != 1 || links[0].URL != "https://www.instagram.com/mira_alt") {
			t.Fatalf("unrelated or unsafe link retained: %+v", links)
		}
	}
}

func TestCompanySocialLinkIsNotAnAccountSelfLink(t *testing.T) {
	page := NewPage(time.Second)
	page.client = mockClient(`<title>mira-test</title><ul class="vcard-details"><li itemprop="worksFor"><a rel="me" href="https://instagram.com/orbit_company">Instagram</a></li><li><a href="https://instagram.com/mira_alt">Instagram</a></li></ul>`, "text/html", 200)
	r := page.Collect(context.Background(), Query{URL: "https://github.com/mira-test", Budget: 1, DiscoverAccounts: true})
	links := researchLinks(r.Profiles[0])
	for _, link := range links {
		if strings.Contains(link.URL, "orbit_company") {
			t.Fatalf("company account linked to person: %+v", links)
		}
	}
	if len(links) != 1 || !strings.Contains(links[0].URL, "mira_alt") {
		t.Fatalf("personal account missing: %+v", links)
	}
}

func TestLinkAggregatorListsPublishedAccounts(t *testing.T) {
	body := `<title>Nadia</title><main><h1>Nadia</h1><a href="https://www.tiktok.com/@nadiaagnes"><span>TikTok</span></a><a href="https://www.instagram.com/nadiaagnes">Instagram</a><a href="https://www.tiktok.com/@someone_else">TikTok</a></main>`
	page := NewPage(time.Second)
	page.client = mockClient(body, "text/html", 200)
	r := page.Collect(context.Background(), Query{URL: "https://linktr.ee/nadiaagnes", Budget: 1, DiscoverAccounts: true})
	links := researchLinks(r.Profiles[0])
	got := map[string]bool{}
	for _, link := range links {
		got[link.URL] = true
	}
	if !got["https://www.tiktok.com/@nadiaagnes"] || !got["https://www.instagram.com/nadiaagnes"] {
		t.Fatalf("published account links missing: %+v", links)
	}
	if got["https://www.tiktok.com/@someone_else"] {
		t.Fatalf("mismatched handle treated as a self-link: %+v", links)
	}
}

func TestAggregatorHandleRequiresASingleCleanProfilePath(t *testing.T) {
	for raw, want := range map[string]string{
		"https://linktr.ee/nadiaagnes":              "nadiaagnes",
		"https://www.linktr.ee/nadiaagnes/":         "nadiaagnes",
		"https://linktr.ee/nadiaagnes?utm_source=x": "",
		"https://linktr.ee/nadiaagnes/links":        "",
		"https://example.com/nadiaagnes":            "",
		"https://linktr.ee":                         "",
	} {
		u, err := cleanURL(raw)
		if err != nil {
			t.Fatalf("clean %s: %v", raw, err)
		}
		if got := aggregatorHandle(u); got != want {
			t.Fatalf("aggregatorHandle(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestAccountDiscoveryBoundsChainsAndPreservesOrigins(t *testing.T) {
	for _, tc := range []struct{ budget, limit, want int }{{1, 5, 1}, {2, 5, 2}, {3, 5, 3}, {5, 2, 2}} {
		calls := 0
		page := NewPage(time.Second)
		page.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			body := `<title>Mira Chen</title><main><a href="https://instagram.com/mira_alt">My Instagram</a></main>`
			switch req.URL.Hostname() {
			case "www.instagram.com":
				body = `<title>Mira Chen (@mira_alt)</title><main><a href="https://github.com/mira-test">My GitHub</a></main>`
			case "github.com":
				body = `<title>mira-test</title><main><a href="https://instagram.com/mira_alt">My Instagram</a></main>`
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
		})}
		d := Discovery{page: page}
		r := d.Collect(context.Background(), Query{URL: "https://mira.example/", DiscoverAccounts: true, Budget: tc.budget, Limit: tc.limit})
		if len(r.Profiles) != tc.want || calls != tc.want || r.Requests != calls {
			t.Fatalf("chain exceeded limits or lost candidates: %+v calls=%d case=%+v", r, calls, tc)
		}
		if len(r.Profiles) > 1 && (r.Profiles[1].LinkedFrom != "https://mira.example/" || !strings.Contains(r.Profiles[1].DiscoveryBasis, "ownership unverified")) {
			t.Fatalf("source assertion lost: %+v", r.Profiles[1])
		}
	}
}
