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
