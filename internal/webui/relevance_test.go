package webui

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func TestRelevanceRanksPagesThatRepeatNameAndContext(t *testing.T) {
	c := domain.Case{
		Target: domain.Target{Name: "Mira Example"},
		Search: &domain.SearchSession{Name: "Mira Example", Company: "Orbit University", Organizations: []string{"Data Science Program"}},
		Candidates: []domain.Candidate{
			{ID: "seed", ProfileURL: "https://cs.orbit.ac.id/people/mira/", Decision: "CONFIRM"},
			{ID: "news", ProfileURL: "https://orbit.ac.id/news/workshop/", Decision: "PENDING"},
			{ID: "namesake", ProfileURL: "https://other.example/mira", Decision: "PENDING", Label: "Mira Example - Bakery owner"},
			{ID: "noise", ProfileURL: "https://news.example/orbit-event", Decision: "PENDING", Label: "Universitas event recap"},
			{ID: "linked", ProfileURL: "https://www.instagram.com/mira.example", LinkedFrom: "https://cs.orbit.ac.id/people/mira", Decision: "PENDING"},
		},
		Evidence: []domain.Evidence{
			{ID: "news-page_text", CandidateID: "news", Type: "page_text", Value: "Speaker Mira Example from Orbit shared tips.", Status: "OBSERVED"},
			{ID: "noise-page_title", CandidateID: "noise", Type: "page_title", Value: "University program week", Status: "OBSERVED"},
			{ID: "linked-page_title", CandidateID: "linked", Type: "page_title", Value: "Mira Example (@mira.example)", Status: "OBSERVED"},
		},
	}
	got := relevance(c)
	want := map[string]string{"news": "likely", "namesake": "possible", "noise": "unlikely", "linked": "likely"}
	for id, level := range want {
		if got[id].Level != level {
			t.Errorf("%s: level %q, want %q (%v)", id, got[id].Level, level, got[id].Reasons)
		}
	}
	// Two fields must not join into the full name.
	split := domain.Case{Search: &domain.SearchSession{Name: "Mira Example"}, Candidates: []domain.Candidate{{ID: "x", ProfileURL: "https://films.example/", DisplayName: "Mira", Label: "Example Films"}}}
	if level := relevance(split)["x"].Level; level != "unlikely" {
		t.Fatalf("name assembled across fields: %s", level)
	}
	// A repeated one-word name is matched as that word.
	mono := domain.Case{Search: &domain.SearchSession{Name: "Mira Mira", Company: "Orbit University"}, Candidates: []domain.Candidate{{ID: "x", ProfileURL: "https://orbit.ac.id/x", Label: "Mira, S.Kom - Orbit University"}}}
	if level := relevance(mono)["x"].Level; level != "likely" {
		t.Fatalf("one-word name: %s", level)
	}
	for title, want := range map[string]bool{
		"Mira, S.Kom - Orbit University": true, "Ibu Mira mengajar": true, "Mira Mira - LinkedIn": true,
		"Mira Putri - Orbit": false, "Selamat kepada SITI MIRA": false, "MIRA ANINDYA PUTRI": false,
	} {
		if got := mentionsOneWordName([]string{title}, "Mira"); got != want {
			t.Errorf("%q: %t, want %t", title, got, want)
		}
	}
}

func TestFirstNameAndAffiliationSupportAFullProfileNameForReview(t *testing.T) {
	c := domain.Case{Target: domain.Target{Name: "Mira"}, Search: &domain.SearchSession{Name: "Mira", Company: "Orbit University"}, Candidates: []domain.Candidate{
		{ID: "match", ProfileURL: "https://www.linkedin.com/in/mira-demo", Label: "Mira Anindya Putri - Orbit University", Decision: "PENDING"},
		{ID: "other", ProfileURL: "https://www.linkedin.com/in/mira-other", Label: "Mira Other Person - Pine Labs", Decision: "PENDING"},
	}}
	got := relevance(c)
	if got["match"].Level != "likely" || got["other"].Level == "likely" {
		t.Fatalf("context did not distinguish full-name candidates: %+v", got)
	}
	if c.Candidates[0].Decision != "PENDING" {
		t.Fatal("relevance ranking confirmed identity")
	}
}

func TestPartOfALongNameMakesAProfileWorthChecking(t *testing.T) {
	c := domain.Case{Search: &domain.SearchSession{Name: "Mira Anindya Example Putri"}, Candidates: []domain.Candidate{
		{ID: "short", ProfileURL: "https://www.linkedin.com/in/mira-anindya-demo", DisplayName: "Mira Anindya", Label: "Mira Anindya - Security Student at Orbit University", Decision: "PENDING"},
		{ID: "firstLast", ProfileURL: "https://www.instagram.com/mira.putri.demo", Label: "Mira Putri (@mira.putri.demo)", Decision: "PENDING"},
		{ID: "oneWord", ProfileURL: "https://other.example/mira", Label: "Mira - Bakery", Decision: "PENDING"},
		{ID: "reversed", ProfileURL: "https://other.example/anindya", Label: "Anindya Mira - Pine Labs", Decision: "PENDING"},
	}}
	got := relevance(c)
	for id, want := range map[string]string{"short": "possible", "firstLast": "possible", "oneWord": "unlikely", "reversed": "unlikely"} {
		if got[id].Level != want {
			t.Errorf("%s: level %q, want %q (%v)", id, got[id].Level, want, got[id].Reasons)
		}
	}
	if reasons := got["short"].Reasons; len(reasons) == 0 || reasons[0] != "Mentions part of the name: Mira Anindya" {
		t.Errorf("short: reasons %v", reasons)
	}
	// Two words of a two-word name are the whole name: no partial match.
	if partialName(" | mira | ", "Mira Example") != "" {
		t.Error("partial match for a two-word name")
	}
}

func TestAnInstitutionSiteIsNotEvidenceOfTheSamePerson(t *testing.T) {
	c := domain.Case{Search: &domain.SearchSession{Name: "Mira Example"}, Candidates: []domain.Candidate{
		{ID: "seed", ProfileURL: "https://student-activity.orbit.ac.id/mira", Decision: "CONFIRM"},
		{ID: "classmate", ProfileURL: "https://student-activity.orbit.ac.id/kevin", Label: "Kevin Example - Cyber - Orbit University", Decision: "PENDING"},
		{ID: "event", ProfileURL: "https://orbit.ac.id/event", Label: "Welcoming party with Mira Example", Decision: "PENDING"},
		{ID: "ownSite", ProfileURL: "https://mira.example/blog", Label: "Notes on CTF tools", Decision: "PENDING"},
		{ID: "home", ProfileURL: "https://mira.example/", Decision: "CONFIRM"},
	}}
	got := relevance(c)
	for id, want := range map[string]string{"classmate": "unlikely", "event": "possible", "ownSite": "possible"} {
		if got[id].Level != want {
			t.Errorf("%s: level %q, want %q (%v)", id, got[id].Level, want, got[id].Reasons)
		}
	}
	for site, want := range map[string]bool{"orbit.ac.id": true, "orbit.edu": true, "kota.go.id": true, "campus.example": false, "mira.example": false, "orbit.co.id": false} {
		if sharedSite(site) != want {
			t.Errorf("sharedSite(%q) = %t, want %t", site, !want, want)
		}
	}
}

// A search on a first name finds the subject's pages under their full name
// ("Haikal Satrio"), and their accounts under handles such as HaikalSatrio.
// Those are worth a look, never "probably not you"; once one page with the
// full name is marked as the subject's, the others become likely.
func TestFirstNameSearchKeepsTheSubjectsOwnPagesInView(t *testing.T) {
	pages := []domain.Candidate{
		{ID: "li", ProfileURL: "https://www.linkedin.com/posts/haikal-satrio-49366b26b_task-2-activity-1", Label: "TASK 2 | Haikal Satrio - LinkedIn", Decision: "PENDING"},
		{ID: "gh", ProfileURL: "https://github.com/HaikalSatrio/NodeTrust", Label: "GitHub - HaikalSatrio/NodeTrust", Decision: "PENDING"},
		{ID: "caps", ProfileURL: "https://example.go.id/resume?id=1", Label: "HAIKAL SATRIO DEWANDARU", Decision: "PENDING"},
		{ID: "other", ProfileURL: "https://shop.example/", Label: "Pokemon cards for sale", Decision: "PENDING"},
	}
	c := domain.Case{Search: &domain.SearchSession{Name: "haikal", Company: "binus"}, Candidates: pages}
	got := relevance(c)
	for id, level := range map[string]string{"li": "possible", "gh": "possible", "caps": "possible", "other": "unlikely"} {
		if got[id].Level != level {
			t.Errorf("%s: %q, want %q (%v)", id, got[id].Level, level, got[id].Reasons)
		}
	}
	// Marking the LinkedIn post as the subject's teaches the full name and
	// the handle.
	c.Candidates = append([]domain.Candidate(nil), pages...)
	c.Candidates[0].Decision = "CONFIRM"
	got = relevance(c)
	for _, id := range []string{"gh", "caps"} {
		if got[id].Level != "likely" {
			t.Errorf("%s after confirming the full name: %q (%v)", id, got[id].Level, got[id].Reasons)
		}
	}
	if got["other"].Level != "unlikely" {
		t.Errorf("unrelated page promoted: %v", got["other"])
	}
	// Another person with the same first name drops once the subject's own
	// full name is known, even with the shared campus clue.
	c.Candidates = append(c.Candidates, domain.Candidate{ID: "namesake", ProfileURL: "https://id.linkedin.com/in/haikal-goffar", Label: "Haikal Goffar - Binus University", Decision: "PENDING"})
	if r := relevance(c)["namesake"]; r.Level != "unlikely" {
		t.Errorf("namesake: %q (%v)", r.Level, r.Reasons)
	}
	// A search that started from a profile address ranks that page first.
	url := domain.Case{Search: &domain.SearchSession{Name: "https://www.instagram.com/arcojeth._/"}, Candidates: []domain.Candidate{
		{ID: "ig", ProfileURL: "https://www.instagram.com/arcojeth._/", Label: "Wiroxablenk (@arcojeth._) | Instagram"},
	}}
	if level := relevance(url)["ig"].Level; level != "likely" {
		t.Errorf("searched page: %q", level)
	}
}
