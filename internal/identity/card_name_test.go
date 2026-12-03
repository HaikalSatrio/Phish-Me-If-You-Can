package identity

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func TestPlaceholderDisplayNameShowsHandle(t *testing.T) {
	c := domain.Case{Target: domain.Target{ID: "t", Name: "Mira Putri"}, Candidates: []domain.Candidate{
		{ID: "ig", DisplayName: "-", Username: "mira_p", Label: "- (@mira_p) | Instagram"},
		{ID: "web", DisplayName: "—", Label: "Some page"},
		{ID: "gh", DisplayName: "Mira Putri", Username: "mirap"},
	}}
	want := map[string]string{"ig": "@mira_p", "web": "", "gh": "Mira Putri"}
	for _, card := range Cards(c) {
		if card.Name != want[card.CandidateID] {
			t.Errorf("%s: name %q, want %q", card.CandidateID, card.Name, want[card.CandidateID])
		}
	}
}
