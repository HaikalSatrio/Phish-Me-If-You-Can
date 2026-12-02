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
  <div class="speaker"><h3>Nadia Example</h3>
    <p>Lecturer, Cyber Security Program. Contact: <a href="mailto:nadia.example@campus.example?subject=hi">email</a></p>
    <a href="https://www.instagram.com/nadia.example/">Instagram</a>
    <img src="/img/speaker-1@2x.png" alt="">
  </div>
  <div class="speaker"><h3>Rudi Other</h3><a href="https://www.instagram.com/rudi.other">Instagram</a> rudi@campus.example</div>
</article>
<footer>Contact us: humas@campus.example <a href="https://x.com/campus">X</a></footer>
</body></html>`
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://campus.example/news/workshop")
	emails, accounts := subjectContacts(doc, base, "Nadia Example")
	if len(emails) != 1 || emails[0] != "nadia.example@campus.example" {
		t.Fatalf("emails: %v", emails)
	}
	if len(accounts) != 1 || !strings.Contains(accounts[0], "instagram.com/nadia.example") {
		t.Fatalf("accounts: %v", accounts)
	}
	if emails, accounts := subjectContacts(doc, base, "Someone Absent"); len(emails)+len(accounts) != 0 {
		t.Fatalf("contacts without the name: %v %v", emails, accounts)
	}
}

func TestFocusedPhrasesDropTheBareName(t *testing.T) {
	q := Query{Name: "Nadia Example", Company: "BINUS University", Organizations: []string{"Cyber Security Program"}, Site: "binus.ac.id", Focused: true}
	phrases := searchPhrases(q)
	if len(phrases) < 3 {
		t.Fatalf("phrases: %v", phrases)
	}
	for _, phrase := range phrases {
		if strings.TrimSpace(phrase) == `"Nadia Example"` {
			t.Fatalf("bare name phrase kept: %v", phrases)
		}
	}
	joined := strings.Join(phrases, " | ")
	if !strings.Contains(joined, "site:binus.ac.id") || !strings.Contains(joined, `"BINUS University"`) || !strings.Contains(joined, `"Cyber Security Program"`) {
		t.Fatalf("phrases: %v", phrases)
	}
	if got := discoveryPhrase(q); got != phrases[0] {
		t.Fatalf("discovery phrase %q, want %q", got, phrases[0])
	}
	if mono := searchPhrases(Query{Name: "Nadia Nadia", Company: "BINUS University", Focused: true}); len(mono) != 1 || mono[0] != `"Nadia" "BINUS University"` {
		t.Fatalf("one-word name phrases: %v", mono)
	}
	q.Company, q.Organizations, q.Site = "", nil, ""
	if phrases := searchPhrases(q); len(phrases) == 0 {
		t.Fatal("focused query without context lost its name phrase")
	}
}

func TestSiteScope(t *testing.T) {
	for raw, want := range map[string]string{
		"https://socs.binus.ac.id/people/nadia/": "binus.ac.id",
		"https://www.example.com/about":          "example.com",
		"https://blog.example.co.uk/x":           "example.co.uk",
		"https://www.instagram.com/nadia":        "",
		"https://scholar.google.com/citations":    "",
		"https://id.wikipedia.org/wiki/Nadia":    "",
	} {
		if got := SiteScope(raw); got != want {
			t.Errorf("SiteScope(%q) = %q, want %q", raw, got, want)
		}
	}
	if ValidSite("https://binus.ac.id") || ValidSite("binus") || !ValidSite("binus.ac.id") {
		t.Fatal("ValidSite accepted a URL or a bare label")
	}
}
