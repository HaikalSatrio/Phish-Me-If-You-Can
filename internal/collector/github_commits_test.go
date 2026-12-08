package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// fakeCommitAPI serves a fictional account's repositories and commits.
func fakeCommitAPI(t *testing.T, commits map[string]string, status map[string]int) (*httptest.Server, *[]string) {
	t.Helper()
	asked := []string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		if r.Header.Get("Authorization") != "" {
			t.Error("commit read must not send a token")
		}
		if code := status[r.URL.Path]; code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(`{"message":"limited"}`))
			return
		}
		if r.URL.Path == "/users/mira-example/repos" {
			w.Write([]byte(`[
				{"name":"orbit-notes","fork":false,"size":12,"owner":{"login":"mira-example"}},
				{"name":"forked-lib","fork":true,"size":900,"owner":{"login":"mira-example"}},
				{"name":"empty","fork":false,"size":0,"owner":{"login":"mira-example"}},
				{"name":"campus-site","fork":false,"size":40,"owner":{"login":"mira-example"}}
			]`))
			return
		}
		if body, ok := commits[r.URL.Path]; ok {
			w.Write([]byte(body))
			return
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(s.Close)
	return s, &asked
}

const orbitNotesCommits = `[
	{"sha":"a1","html_url":"https://github.com/mira-example/orbit-notes/commit/a1","commit":{"author":{"email":"mira@orbit.example"}},"author":{"login":"mira-example"}},
	{"sha":"a2","html_url":"https://github.com/mira-example/orbit-notes/commit/a2","commit":{"author":{"email":"1234+mira-example@users.noreply.github.com"}},"author":{"login":"mira-example"}},
	{"sha":"a3","html_url":"https://github.com/mira-example/orbit-notes/commit/a3","commit":{"author":{"email":"mira@laptop.local"}},"author":{"login":"mira-example"}},
	{"sha":"a4","html_url":"https://github.com/mira-example/orbit-notes/commit/a4","commit":{"author":{"email":"kevin@example.org"}},"author":{"login":"kevin-example"}},
	{"sha":"a5","html_url":"https://github.com/mira-example/orbit-notes/commit/a5","commit":{"author":{"email":"unlinked@example.org"}},"author":null},
	{"sha":"a6","html_url":"https://github.com/mira-example/orbit-notes/commit/a6","commit":{"author":{"email":"MIRA@orbit.example"}},"author":{"login":"Mira-Example"}}
]`

const campusSiteCommits = `[
	{"sha":"b1","html_url":"https://github.com/mira-example/campus-site/commit/b1","commit":{"author":{"email":"mira.putri@campus.example"}},"author":{"login":"mira-example"}}
]`

func TestCommitEmailsKeepOnlyTheAccountsOwnAddresses(t *testing.T) {
	s, asked := fakeCommitAPI(t, map[string]string{
		"/repos/mira-example/orbit-notes/commits": orbitNotesCommits,
		"/repos/mira-example/campus-site/commits": campusSiteCommits,
	}, nil)
	g := NewGitHub(time.Second, "")
	g.base = s.URL
	read := g.CommitEmails(context.Background(), "mira-example", 10)
	got := []string{}
	for _, e := range read.Emails {
		got = append(got, e.Address)
	}
	// Not kept: GitHub noreply, a machine-local address, another account's
	// commit, a commit GitHub did not link to any account, and a duplicate.
	if strings.Join(got, ",") != "mira@orbit.example,mira.putri@campus.example" {
		t.Fatalf("emails %v", got)
	}
	// Forks and empty repositories are not read.
	if read.Requests != 3 || len(*asked) != 3 || read.Status != "SUCCESS" {
		t.Fatalf("requests %d asked %v status %s", read.Requests, *asked, read.Status)
	}
	if !strings.Contains((*asked)[1], "author=mira-example") {
		t.Fatalf("commits not filtered by author: %v", *asked)
	}
	source := read.Emails[0].Source
	if source.URL != "https://github.com/mira-example/orbit-notes/commit/a1" || source.Rule != githubCommitRule || len(source.ResponseSHA256) != 64 || !strings.HasPrefix(source.RequestURL, s.URL+"/repos/mira-example/orbit-notes/commits?") || source.ObservedAt == "" {
		t.Fatalf("provenance %+v", source)
	}
	if len(read.Receipts) != 3 || read.Receipts[0].Rule != "github-repos-v1" {
		t.Fatalf("receipts %+v", read.Receipts)
	}
}

func TestCommitEmailsRespectLimits(t *testing.T) {
	commits := map[string]string{"/repos/mira-example/orbit-notes/commits": orbitNotesCommits, "/repos/mira-example/campus-site/commits": campusSiteCommits}

	// A rate limit stops the read at once and is not reported as "no email".
	s, asked := fakeCommitAPI(t, commits, map[string]int{"/repos/mira-example/orbit-notes/commits": 403})
	g := NewGitHub(time.Second, "")
	g.base = s.URL
	read := g.CommitEmails(context.Background(), "mira-example", 10)
	if read.Status != "BLOCKED" || len(*asked) != 2 || len(read.Emails) != 0 {
		t.Fatalf("rate limit: status %s asked %v", read.Status, *asked)
	}

	// The budget bounds the requests.
	s, asked = fakeCommitAPI(t, commits, nil)
	g.base = s.URL
	read = g.CommitEmails(context.Background(), "mira-example", 2)
	if read.Requests != 2 || len(*asked) != 2 || len(read.Emails) != 1 || read.Events[0].Status != "NOT_CHECKED" {
		t.Fatalf("budget: requests %d asked %v events %+v", read.Requests, *asked, read.Events)
	}

	// A failure on one repository keeps the addresses found in another.
	s, _ = fakeCommitAPI(t, commits, map[string]int{"/repos/mira-example/campus-site/commits": 500})
	g.base = s.URL
	read = g.CommitEmails(context.Background(), "mira-example", 10)
	if read.Status != "SUCCESS" || len(read.Emails) != 1 {
		t.Fatalf("partial failure: %+v", read)
	}

	// An account with no public commits is EMPTY, not a failure.
	s, _ = fakeCommitAPI(t, map[string]string{"/repos/mira-example/orbit-notes/commits": `[]`, "/repos/mira-example/campus-site/commits": `[]`}, nil)
	g.base = s.URL
	if read = g.CommitEmails(context.Background(), "mira-example", 10); read.Status != "EMPTY" {
		t.Fatalf("no commits: %+v", read)
	}

	if read = g.CommitEmails(context.Background(), "not a login", 10); read.Status != "FAILED" || read.Requests != 0 {
		t.Fatalf("invalid login: %+v", read)
	}
}

func TestPublicCommitEmail(t *testing.T) {
	for raw, want := range map[string]string{
		"Mira@Orbit.Example":                 "mira@orbit.example",
		"mira.putri@campus.example":          "mira.putri@campus.example",
		"1234+mira@users.noreply.github.com": "",
		"noreply@github.com":                 "",
		"mira@laptop.local":                  "",
		"mira@localhost":                     "",
		"mira@MacBook-Pro.lan":               "",
		"Mira Example <mira@orbit.example>":  "",
		"not an email":                       "",
		"":                                   "",
	} {
		got, ok := publicCommitEmail(raw)
		if got != want || ok != (want != "") {
			t.Errorf("%q: got %q %v want %q", raw, got, ok, want)
		}
	}
}

// Only the page the operator chose gets the commit read; accounts derived
// from other clues keep the plain page fetch.
func TestDiscoveryPassesGitHubCommitsOnlyToTheChosenPage(t *testing.T) {
	page := &scriptedCollector{result: Result{Status: "EMPTY", Requests: 1}}
	d := Discovery{page: page}
	d.Collect(context.Background(), Query{URL: "https://github.com/mira-example", Accounts: []domain.AccountClue{{Platform: "devto", Username: "mira_example"}}, GitHubCommits: true, Budget: 3, Limit: 1})
	if len(page.queries) != 2 || !page.queries[0].GitHubCommits || page.queries[0].URL != "https://github.com/mira-example" || page.queries[1].GitHubCommits {
		t.Fatalf("anchor queries: %+v", page.queries)
	}
}

func TestPublicPageAddsCommitEmailsOnlyWhenAsked(t *testing.T) {
	s, asked := fakeCommitAPI(t, map[string]string{"/repos/mira-example/orbit-notes/commits": orbitNotesCommits, "/repos/mira-example/campus-site/commits": `[]`}, nil)
	profile := Profile{URL: "https://github.com/mira-example", SourceURL: "https://github.com/mira-example", Login: "mira-example", Facts: []Fact{{"page_title", "mira-example (Mira Example)"}}}
	page := &scriptedCollector{result: Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{profile}}}
	gh := NewGitHub(time.Second, "")
	gh.base = s.URL
	p := &publicPage{page: page, github: gh}

	r := p.Collect(context.Background(), Query{URL: "https://github.com/mira-example", Budget: 10})
	if len(*asked) != 0 || len(r.Profiles[0].Facts) != 1 {
		t.Fatalf("commit read without being asked: %v", *asked)
	}

	r = p.Collect(context.Background(), Query{URL: "https://github.com/mira-example", Budget: 10, GitHubCommits: true})
	got := r.Profiles[0]
	if len(r.Profiles) != 1 || len(got.Facts) != 2 || got.Facts[1] != (Fact{"email", "mira@orbit.example"}) || r.Requests != 4 || len(r.Receipts) != 0 {
		t.Fatalf("commit emails not added: %+v", r)
	}
	if source := SourceForFact(got, got.Facts[1]); source.Rule != githubCommitRule || !strings.Contains(source.URL, "/commit/a1") {
		t.Fatalf("email provenance %+v", source)
	}
	if page.queries[1].Budget != 10-githubCommitRequests {
		t.Fatalf("page did not leave budget for the commit read: %d", page.queries[1].Budget)
	}

	// A profile page that could not be read still yields the evidence for
	// the confirmed account.
	page.result = Result{Status: "BLOCKED", Requests: 1}
	r = p.Collect(context.Background(), Query{URL: "https://github.com/mira-example", Budget: 10, GitHubCommits: true})
	if r.Status != "SUCCESS" || len(r.Profiles) != 1 || r.Profiles[0].Login != "mira-example" || len(r.Profiles[0].Facts) != 1 {
		t.Fatalf("minimal profile: %+v", r)
	}
}
