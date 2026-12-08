package collector

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

var answered = []domain.AccessEvent{{Host: "www.instagram.com", Outcome: "RESPONSE"}}

func TestNameHandles(t *testing.T) {
	linked := Profile{URL: "https://id.linkedin.com/in/haikal-satrio-49366b26b", Facts: []Fact{{Type: "search_title", Value: "Haikal Satrio - Student"}, {Type: "search_snippet", Value: "Haikal Satrio Dewandaru, Binus"}}}
	other := Profile{URL: "https://www.instagram.com/haikal_s/", Facts: []Fact{{Type: "search_title", Value: "Haikal Satrio"}}}
	for _, tc := range []struct {
		name     string
		profiles []Profile
		want     []string
	}{
		{"Haikal Satrio Dewandaru", []Profile{linked, other}, []string{"haikal_satrio", "haikalsatrio", "haikal.satrio"}},
		{"Satrio Dewandaru Haikal", []Profile{linked}, []string{"haikal_satrio", "satrio_dewandaru", "satriodewandaru", "satrio.dewandaru"}},
		{"José Álvarez", nil, []string{"jose_alvarez", "josealvarez", "jose.alvarez"}},
		{"Nguyen Van An", nil, []string{"nguyen_van", "nguyenvan", "nguyen.van"}},
		{"Mira", nil, nil},
		// A one-word name is too ambiguous on its own, but a profile slug the
		// search already matched supplies the missing surname.
		{"Haikal", []Profile{linked}, []string{"haikal_satrio"}},
		// A slug that does not begin with the supplied word is not adopted,
		// even when the page mentions the name.
		{"Haikal", []Profile{{URL: "https://id.linkedin.com/in/satrio-haikal-49366b26b", Facts: []Fact{{Type: "search_title", Value: "Haikal Satrio"}}}}, nil},
		{"Haikal", []Profile{other}, nil},
	} {
		if got := nameHandles(tc.name, tc.profiles); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestRecoverProfileURL(t *testing.T) {
	for _, tc := range []struct{ raw, title, content, want string }{
		{"http:///go/v1/abc", "- (@haikal_satrio) • Instagram photos and videos", "", "https://www.instagram.com/haikal_satrio"},
		{"/go/v1/abc", "satrio dewandaru (@satrio_dewandaru)", "See Instagram photos and videos from satrio dewandaru (@satrio_dewandaru)", "https://www.instagram.com/satrio_dewandaru"},
		{"/go/v1/abc", "Mira (@mira.art) | TikTok", "", "https://www.tiktok.com/@mira.art"},
		{"/go/v1/abc", "Some article", "no handle", "/go/v1/abc"},
		{"https://example.org/a", "Mira (@mira) • Instagram", "", "https://example.org/a"},
	} {
		if got := recoverProfileURL(tc.raw, tc.title, tc.content); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.title, got, tc.want)
		}
	}
}

// A handle built from the subject's name proves nothing by itself: Instagram
// repeats it in the page title ("Other Name (@mira_example)"), in a username
// fact and in post data, and folded into words it reads as "mira example".
// Only the account's own name, bio or captions may name the subject.
func TestCheckNameHandlesIgnoresTheGuessedHandle(t *testing.T) {
	q := Query{Name: "Mira Example", Limit: 3, Budget: 40}
	profile := func(display, caption string) Profile {
		return Profile{URL: "https://www.instagram.com/mira_example/", Platform: "instagram", Login: "mira_example", Name: display, Facts: []Fact{
			{Type: "username", Value: "mira_example"},
			{Type: "name", Value: display},
			{Type: "page_title", Value: display + " (@mira_example) | Instagram"},
			{Type: "instagram_post", Value: `{"owner":"@Mira_Example","caption":"` + caption + `"}`},
		}}
	}
	for _, tc := range []struct {
		label string
		p     Profile
		keep  bool
	}{
		{"other person behind the guessed handle", profile("orbit_runner", "weekend trip"), false},
		{"display name names the subject", profile("Mira Example", "weekend trip"), true},
		{"caption names the subject", profile("orbit_runner", "Mira Example at Orbit University"), true},
		{"only a mention of the handle itself", profile("orbit_runner", "follow @mira_example"), false},
	} {
		p := tc.p
		page := &anchorPage{response: func(Query) Result {
			return Result{Status: "SUCCESS", Requests: 1, Access: answered, Profiles: []Profile{p}}
		}}
		d := Discovery{page: page}
		r := Result{}
		d.checkNameHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
		if kept := len(r.Profiles) == 1; kept != tc.keep {
			t.Errorf("%s: kept=%v want %v (events %+v)", tc.label, kept, tc.keep, r.Events)
		}
	}
}

func TestCheckNameHandles(t *testing.T) {
	instagram := func(names map[string]string) (*anchorPage, *[]string) {
		asked := []string{}
		return &anchorPage{response: func(q Query) Result {
			asked = append(asked, q.URL)
			for handle, text := range names {
				if strings.Contains(q.URL, "/"+handle+"/") {
					url := "https://www.instagram.com/" + handle + "/"
					return Result{Status: "SUCCESS", Requests: 1, Access: answered, Profiles: []Profile{{URL: url, Platform: "instagram", Name: "-", Facts: []Fact{{Type: "instagram_post", Value: text}}}}}
				}
			}
			return Result{Status: "FAILED", Requests: 1, Access: answered}
		}}, &asked
	}
	search := func(n int) []Profile {
		out := []Profile{}
		for i := range n {
			out = append(out, Profile{URL: "https://www.facebook.com/groups/1/posts/" + strings.Repeat("1", i+1) + "/", Facts: []Fact{{Type: "search_title", Value: "post"}}})
		}
		return out
	}
	q := Query{Name: "Haikal Satrio Dewandaru", Limit: 3, Budget: 40}

	// Kept when a sampled caption names the subject, even with a blank display name.
	page, asked := instagram(map[string]string{"haikalsatrio": `{"caption":"I'm Haikal Satrio Dewandaru from Binus"}`})
	d := Discovery{page: page}
	r := Result{Profiles: search(3)}
	d.checkNameHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	if len(*asked) != 2 || len(r.Profiles) != 3 || r.Profiles[2].URL != "https://www.instagram.com/haikalsatrio/" || !strings.Contains(r.Profiles[2].DiscoveryBasis, "ownership unverified") {
		t.Fatalf("handle check: asked=%v profiles=%+v", *asked, r.Profiles)
	}

	// A namesake whose profile never names the subject is not kept.
	page, asked = instagram(map[string]string{"haikal_satrio": `{"caption":"weekend trip"}`})
	d = Discovery{page: page}
	r = Result{Profiles: search(1)}
	d.checkNameHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	if len(*asked) != maxHandleChecks || len(r.Profiles) != 1 {
		t.Fatalf("namesake kept: asked=%v profiles=%+v", *asked, r.Profiles)
	}

	// Skipped when search already found Instagram, or the search names a handle.
	page, asked = instagram(nil)
	d = Discovery{page: page}
	r = Result{Profiles: []Profile{{URL: "https://www.instagram.com/someone/"}}}
	d.checkNameHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	scoped := q
	scoped.Username = "haikal"
	d.checkNameHandles(context.Background(), scoped, &Result{}, map[string]bool{}, map[string]int{})
	if len(*asked) != 0 {
		t.Fatalf("unexpected handle checks: %v", *asked)
	}

	// A Deep Search from a confirmed LinkedIn profile guesses from the full
	// name it carries; one from an Instagram account, a follow-up search
	// without a seed page, and a plain search for one URL do not.
	linkedin := "https://id.linkedin.com/in/haikal-satrio-49366b26b"
	page, asked = instagram(map[string]string{"haikal_satrio": `{"caption":"Haikal Satrio at Binus"}`})
	d = Discovery{page: page}
	deep := Query{Name: "Haikal Satrio", Focused: true, URL: linkedin, URLs: []string{linkedin}, Accounts: []domain.AccountClue{{Platform: "linkedin", Username: "haikal-satrio-49366b26b"}}, Limit: 80, Budget: 100}
	r = Result{}
	d.checkNameHandles(context.Background(), deep, &r, map[string]bool{}, map[string]int{})
	if len(*asked) != 1 || len(r.Profiles) != 1 || r.Profiles[0].URL != "https://www.instagram.com/haikal_satrio/" {
		t.Fatalf("deep search from LinkedIn: asked=%v profiles=%+v", *asked, r.Profiles)
	}
	page, asked = instagram(nil)
	d = Discovery{page: page}
	fromInstagram := deep
	fromInstagram.URL, fromInstagram.URLs = "https://www.instagram.com/haikal_satrio/", []string{"https://www.instagram.com/haikal_satrio/"}
	fromInstagram.Accounts = []domain.AccountClue{{Platform: "instagram", Username: "haikal_satrio"}}
	followUp := Query{Name: "Haikal Satrio", Focused: true, Topics: []string{"Binus"}, Limit: 80, Budget: 40}
	onePage := Query{Name: "Haikal Satrio", URL: linkedin, Limit: 3, Budget: 40}
	for _, skip := range []Query{fromInstagram, followUp, onePage} {
		d.checkNameHandles(context.Background(), skip, &Result{}, map[string]bool{}, map[string]int{})
	}
	if len(*asked) != 0 {
		t.Fatalf("unexpected handle checks: %v", *asked)
	}

	// A network failure is not read as "no profile", and stops the checks.
	unreachable := &anchorPage{response: func(q Query) Result {
		return Result{Status: "FAILED", Requests: 1, Access: []domain.AccessEvent{{Outcome: "NETWORK_ERROR"}}}
	}}
	d = Discovery{page: unreachable}
	r = Result{}
	d.checkNameHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	if len(unreachable.queries) != 1 || r.Events[len(r.Events)-1].Status != "NOT_CHECKED" {
		t.Fatalf("unreachable Instagram read as missing profile: %+v", r.Events)
	}

	// Stops after Instagram limits anonymous access.
	blocked := &anchorPage{response: func(q Query) Result { return Result{Status: "BLOCKED", Requests: 1} }}
	d = Discovery{page: blocked}
	r = Result{}
	d.checkNameHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	if r.Requests != 1 || r.Events[len(r.Events)-1].Status != "BLOCKED" {
		t.Fatalf("blocked access not respected: %+v", r)
	}
}

func TestCheckGitHubHandles(t *testing.T) {
	github := func(names map[string]string) (*anchorPage, *[]string) {
		asked := []string{}
		resp := func(q Query) Result {
			asked = append(asked, q.URL)
			for handle, text := range names {
				if q.URL != "https://github.com/"+handle {
					continue
				}
				return Result{Status: "SUCCESS", Requests: 1, Access: answered, Profiles: []Profile{
					{
						URL:      "https://github.com/" + handle,
						Platform: "github",
						Login:    handle,
						Facts:    []Fact{{Type: "profile_description", Value: text}},
					},
				}}
			}
			return Result{Status: "EMPTY", Requests: 1, Access: answered}
		}
		return &anchorPage{response: resp}, &asked
	}
	q := Query{Name: "Haikal Satrio Dewandaru", Limit: 3, Budget: 40}

	// GitHub logins take no dots or underscores, so only the joined guess runs.
	page, asked := github(map[string]string{"haikalsatrio": "Student at Binus University. Haikal Satrio Dewandaru."})
	d := Discovery{page: page}
	r := Result{}
	d.checkGitHubHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	if len(*asked) != 1 || (*asked)[0] != "https://github.com/haikalsatrio" || len(r.Profiles) != 1 {
		t.Fatalf("github handle check: asked=%v profiles=%+v", *asked, r.Profiles)
	}
	if r.Events[len(r.Events)-1].Status != "SUCCESS" {
		t.Fatalf("handle listing did not name the subject: %+v", r.Events)
	}

	// An account at the guessed login whose own text never names the subject
	// is a namesake, not the subject: the login alone proves nothing.
	page, asked = github(map[string]string{"haikalsatrio": "Rust and coffee."})
	d = Discovery{page: page}
	r = Result{}
	d.checkGitHubHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	if len(*asked) != 1 || len(r.Profiles) != 1 || r.Profiles[0].Login != "haikalsatrio" {
		t.Fatalf("name-spelling login not kept for review: asked=%v profiles=%+v", *asked, r.Profiles)
	}
	if !strings.Contains(r.Profiles[0].DiscoveryBasis, "ownership unverified") {
		t.Fatalf("name-derived lead lost its basis: %q", r.Profiles[0].DiscoveryBasis)
	}
	if r.Events[len(r.Events)-1].Status != "SUCCESS" {
		t.Fatalf("name-spelling login not reported: %+v", r.Events)
	}

	// A login that does not spell the subject's name and whose page names
	// nobody is not a lead at all.
	page, asked = github(map[string]string{"haikalsatrio": ""})
	d = Discovery{page: page}
	r = Result{}
	odd := Query{Name: "Rani Wijaya Kusuma", Limit: 3, Budget: 40}
	d.checkGitHubHandles(context.Background(), odd, &r, map[string]bool{}, map[string]int{})
	if len(*asked) != 1 || len(r.Profiles) != 0 || r.Events[len(r.Events)-1].Status != "EMPTY" {
		t.Fatalf("unrelated login kept: asked=%v profiles=%+v events=%+v", *asked, r.Profiles, r.Events)
	}

	// Skipped when GitHub is already among the results, or the search names a
	// login, or the query is scoped to another platform.
	page, asked = github(nil)
	d = Discovery{page: page}
	r = Result{Profiles: []Profile{{URL: "https://github.com/someone"}}}
	d.checkGitHubHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	scoped := q
	scoped.Username = "haikalsatrio"
	d.checkGitHubHandles(context.Background(), scoped, &Result{}, map[string]bool{}, map[string]int{})
	other := q
	other.Platform = "instagram"
	d.checkGitHubHandles(context.Background(), other, &Result{}, map[string]bool{}, map[string]int{})
	if len(*asked) != 0 {
		t.Fatalf("unexpected github checks: %v", *asked)
	}
}
