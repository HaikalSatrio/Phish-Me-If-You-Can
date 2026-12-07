package collector

import (
	"context"
	"strings"
	"testing"
)

func TestCompanySeedsGiveSiteAndSpellingHints(t *testing.T) {
	if got := CompanySites("Binus", 2); strings.Join(got, ",") != "binus.ac.id,binus.edu" {
		t.Fatalf("binus domains: %v", got)
	}
	if got := CompanySites("Orbit University", 2); len(got) != 0 {
		t.Fatalf("unknown company guessed a domain: %v", got)
	}
	if got := CompanyAliases("binus"); len(got) == 0 {
		t.Fatal("binus has no fuller spelling")
	}
	for clue, want := range map[string]bool{
		"Haikal Satrio Dewandaru - Bina Nusantara University": true,
		"Student at BINUS University":                         true,
		"Haikal - Bakery owner":                               false,
	} {
		if got := AffiliationMention("binus", clue); got != want {
			t.Errorf("AffiliationMention(%q): %v want %v", clue, got, want)
		}
	}
	if !AffiliationMatches("binus", "Bina Nusantara University") {
		t.Fatal("fuller spelling did not match the company clue")
	}
	if AffiliationMatches("binus", "Pine Labs") {
		t.Fatal("unrelated employer matched the company clue")
	}
}

func TestShortKeywordRequiresAffiliationOrFullName(t *testing.T) {
	q := Query{Name: "Haikal", Company: "binus"}
	for _, tc := range []struct {
		raw, title, snippet string
		want                bool
	}{
		{"https://www.linkedin.com/in/haikal-sd", "Haikal Satrio Dewandaru - BINUS University", "Student at Bina Nusantara University.", true},
		{"https://binus.ac.id/students/haikal", "Haikal", "Haikal - Student repository.", true},
		{"https://www.linkedin.com/in/haikal-bakery", "Haikal - Bakery owner", "Haikal runs a bakery.", false},
		{"https://www.instagram.com/haikal_satrio", "Haikal Satrio (@haikal_satrio)", "Photos by Haikal Satrio.", true},
	} {
		if got := relevantSearchResult(q, tc.raw, tc.title, tc.snippet); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.raw, got, tc.want)
		}
	}
	if !ExpandsName("Haikal", "Haikal Satrio Dewandaru") || ExpandsName("Haikal", "Satrio Dewandaru") {
		t.Fatal("fuller-name detection is wrong")
	}
}

func TestShortKeywordSearchIncludesCompanySiteAndSpelling(t *testing.T) {
	q := Query{Name: "Haikal", Company: "binus", Limit: 20, Budget: 10}
	phrases := searchPhrases(q)
	joined := strings.Join(phrases, " | ")
	if !strings.Contains(joined, `site:binus.ac.id`) || !strings.Contains(joined, `"bina nusantara"`) {
		t.Fatalf("company hints missing from phrases: %q", phrases)
	}
	if phrases[0] != `"Haikal" "binus"` || phrases[len(phrases)-1] != `Haikal binus` {
		t.Fatalf("short-name context lost: %q", phrases)
	}
	// An operator-supplied site outranks the company seed.
	q.Site = "students.binus.ac.id"
	if got := searchPhrases(q); !strings.Contains(strings.Join(got, " | "), "site:students.binus.ac.id") {
		t.Fatalf("operator site dropped: %q", got)
	}
}

func TestDiscoveryRepeatsWithFullerNameFoundInTitles(t *testing.T) {
	var names []string
	index := &anchorPage{response: func(q Query) Result {
		names = append(names, q.Name)
		if q.Name == "Haikal" {
			return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{{URL: "https://www.linkedin.com/in/haikal-sd", Facts: []Fact{{"search_title", "Haikal Satrio Dewandaru - BINUS University"}, {"search_snippet", "Student at Bina Nusantara University."}}}}}
		}
		return Result{Status: "SUCCESS", Requests: 1, Profiles: []Profile{{URL: "https://binus.ac.id/people/haikal-satrio-dewandaru", Facts: []Fact{{"search_title", "Haikal Satrio Dewandaru"}}}}}
	}}
	d := Discovery{providers: []Collector{index}, page: &anchorPage{response: func(Query) Result { return Result{Status: "SUCCESS"} }}}
	r := d.Collect(context.Background(), Query{Name: "Haikal", Company: "binus", Limit: 10, Budget: 6})
	if len(names) < 2 || names[0] != "Haikal" || names[1] != "Haikal Satrio Dewandaru" {
		t.Fatalf("fuller name was not searched: %v", names)
	}
	if len(r.Profiles) < 2 {
		t.Fatalf("fuller-name results were not collected: %+v", r.Profiles)
	}
	if r.Requests > 6 {
		t.Fatalf("budget exceeded: %d", r.Requests)
	}
}
