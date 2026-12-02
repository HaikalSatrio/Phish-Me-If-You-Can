package webui

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func TestRelevanceRanksPagesThatRepeatNameAndContext(t *testing.T) {
	c := domain.Case{
		Target: domain.Target{Name: "Nadia Example"},
		Search: &domain.SearchSession{Name: "Nadia Example", Company: "BINUS University", Organizations: []string{"Cyber Security Program"}},
		Candidates: []domain.Candidate{
			{ID: "seed", ProfileURL: "https://socs.binus.ac.id/people/nadia/", Decision: "CONFIRM"},
			{ID: "news", ProfileURL: "https://binus.ac.id/news/workshop/", Decision: "PENDING"},
			{ID: "namesake", ProfileURL: "https://other.example/nadia", Decision: "PENDING", Label: "Nadia Example - Bakery owner"},
			{ID: "noise", ProfileURL: "https://news.example/binus-event", Decision: "PENDING", Label: "Universitas event recap"},
			{ID: "linked", ProfileURL: "https://www.instagram.com/nadia.example", LinkedFrom: "https://socs.binus.ac.id/people/nadia", Decision: "PENDING"},
		},
		Evidence: []domain.Evidence{
			{ID: "news-page_text", CandidateID: "news", Type: "page_text", Value: "Speaker Nadia Example from BINUS shared tips.", Status: "OBSERVED"},
			{ID: "noise-page_title", CandidateID: "noise", Type: "page_title", Value: "University program week", Status: "OBSERVED"},
			{ID: "linked-page_title", CandidateID: "linked", Type: "page_title", Value: "Nadia Example (@nadia.example)", Status: "OBSERVED"},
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
	split := domain.Case{Search: &domain.SearchSession{Name: "Nadia Example"}, Candidates: []domain.Candidate{{ID: "x", ProfileURL: "https://films.example/", DisplayName: "Nadia", Label: "Example Films"}}}
	if level := relevance(split)["x"].Level; level != "unlikely" {
		t.Fatalf("name assembled across fields: %s", level)
	}
	// A repeated one-word name is matched as that word.
	mono := domain.Case{Search: &domain.SearchSession{Name: "Nadia Nadia", Company: "BINUS University"}, Candidates: []domain.Candidate{{ID: "x", ProfileURL: "https://binus.ac.id/x", Label: "Nadia, S.Kom - BINUS University"}}}
	if level := relevance(mono)["x"].Level; level != "likely" {
		t.Fatalf("one-word name: %s", level)
	}
	for title, want := range map[string]bool{
		"Nadia, S.Kom - BINUS University": true, "Ibu Nadia mengajar": true, "Nadia Nadia - LinkedIn": true,
		"Nadia Putri - BINUS": false, "Selamat kepada SITI NADIA": false, "NADIA NINDIA PUTRI": false,
	} {
		if got := mentionsOneWordName([]string{title}, "Nadia"); got != want {
			t.Errorf("%q: %t, want %t", title, got, want)
		}
	}
}
