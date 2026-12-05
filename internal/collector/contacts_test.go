package collector

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestSubjectContactsStayNextToTheName(t *testing.T) {
	page := `<html><body>
<header><a href="https://www.instagram.com/campus_official">Campus</a> info@campus.example</header>
<article>
  <p>The workshop was opened by the dean.</p>
  <div class="speaker"><h3>Mira Example</h3>
    <p>Lecturer, Data Science Program. Contact: <a href="mailto:mira.example@campus.example?subject=hi">email</a></p>
    <a href="https://www.instagram.com/mira.example/">Instagram</a>
    <img src="/img/speaker-1@2x.png" alt="">
  </div>
  <div class="speaker"><h3>Rudi Other</h3><a href="https://www.instagram.com/rudi.other">Instagram</a> rudi@campus.example</div>
</article>
<footer>Contact us: office@campus.example <a href="https://x.com/campus">X</a></footer>
</body></html>`
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://campus.example/news/workshop")
	emails, accounts := subjectContacts(doc, base, "Mira Example")
	if len(emails) != 1 || emails[0] != "mira.example@campus.example" {
		t.Fatalf("emails: %v", emails)
	}
	if len(accounts) != 1 || !strings.Contains(accounts[0], "instagram.com/mira.example") {
		t.Fatalf("accounts: %v", accounts)
	}
	if emails, accounts := subjectContacts(doc, base, "Someone Absent"); len(emails)+len(accounts) != 0 {
		t.Fatalf("contacts without the name: %v %v", emails, accounts)
	}
}

func TestFocusedPhrasesDropTheBareName(t *testing.T) {
	q := Query{Name: "Mira Example", Company: "Orbit University", Organizations: []string{"Data Science Program"}, Site: "orbit.ac.id", Focused: true}
	phrases := searchPhrases(q)
	if len(phrases) < 3 {
		t.Fatalf("phrases: %v", phrases)
	}
	for _, phrase := range phrases {
		if strings.TrimSpace(phrase) == `"Mira Example"` {
			t.Fatalf("bare name phrase kept: %v", phrases)
		}
	}
	joined := strings.Join(phrases, " | ")
	if !strings.Contains(joined, "site:orbit.ac.id") || !strings.Contains(joined, `"Orbit University"`) || !strings.Contains(joined, `"Data Science Program"`) {
		t.Fatalf("phrases: %v", phrases)
	}
	if got := discoveryPhrase(q); got != phrases[0] {
		t.Fatalf("discovery phrase %q, want %q", got, phrases[0])
	}
	if mono := searchPhrases(Query{Name: "Mira Mira", Company: "Orbit University", Focused: true}); len(mono) != 1 || mono[0] != `"Mira" "Orbit University"` {
		t.Fatalf("one-word name phrases: %v", mono)
	}
	q.Company, q.Organizations, q.Site = "", nil, ""
	if phrases := searchPhrases(q); len(phrases) == 0 {
		t.Fatal("focused query without context lost its name phrase")
	}
}

func TestSiteScope(t *testing.T) {
	for raw, want := range map[string]string{
		"https://cs.orbit.ac.id/people/mira/":  "orbit.ac.id",
		"https://www.example.com/about":        "example.com",
		"https://blog.example.co.uk/x":         "example.co.uk",
		"https://www.instagram.com/mira":       "",
		"https://scholar.google.com/citations": "",
		"https://id.wikipedia.org/wiki/Mira":   "",
	} {
		if got := SiteScope(raw); got != want {
			t.Errorf("SiteScope(%q) = %q, want %q", raw, got, want)
		}
	}
	if ValidSite("https://orbit.ac.id") || ValidSite("orbit") || !ValidSite("orbit.ac.id") {
		t.Fatal("ValidSite accepted a URL or a bare label")
	}
}

func TestFocusedPhrasesRunNameAloneAndWithCompanyAndRole(t *testing.T) {
	q := Query{Name: "Mira Example", Company: "Orbit University", Role: "Data Science Student", Focused: true}
	phrases := searchPhrases(q)
	joined := strings.Join(phrases, " | ")
	if !strings.Contains(joined, `"Mira Example" "Orbit University" "Data Science Student"`) {
		t.Fatalf("company and role phrase missing: %v", phrases)
	}
	nameIndex, roleIndex, companyIndex := -1, -1, -1
	for i, phrase := range phrases {
		switch {
		case phrase == `"Mira Example"`:
			nameIndex = i
		case phrase == `"Mira Example" "Orbit University" "Data Science Student"`:
			roleIndex = i
		case phrase == `"Mira Example" "Orbit University"`:
			companyIndex = i
		}
	}
	if nameIndex < 0 || roleIndex < 0 || companyIndex < 0 || !(nameIndex < roleIndex && roleIndex < companyIndex) {
		t.Fatalf("focused role phrases are missing or out of order: %v", phrases)
	}
	if len(phrases) > maxSearchPhrases {
		t.Fatalf("phrase cap exceeded: %d", len(phrases))
	}
}

func TestFocusedFullNameKeepsAnExactQueryBeforeContext(t *testing.T) {
	q := Query{Name: "Mira Anindya Putri", Company: "Orbit University", Location: "Test City", Site: "portfolio.example", Focused: true}
	phrases := searchPhrases(q)
	if len(phrases) != 4 || phrases[0] != `"Mira Anindya Putri"` || !strings.Contains(strings.Join(phrases, " | "), "site:portfolio.example") {
		t.Fatalf("full name lost outside personal site: %v", phrases)
	}
	q.Name = "Mira"
	for _, phrase := range searchPhrases(q) {
		if phrase == `"Mira"` {
			t.Fatal("ambiguous first name expanded without context")
		}
	}
}
