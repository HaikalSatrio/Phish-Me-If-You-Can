package webui

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// Only a confirmed GitHub seed asks for the commit email read.
func TestGitHubSeedNeedsAConfirmedGitHubAccount(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{
		{ID: "gh", Decision: "CONFIRM", ProfileURL: "https://github.com/mira-example"},
		{ID: "gh-pending", Decision: "PENDING", ProfileURL: "https://github.com/mira-example-2"},
		{ID: "ig", Decision: "CONFIRM", ProfileURL: "https://www.instagram.com/mira_example/"},
	}}
	for _, tc := range []struct {
		ids  []string
		want bool
	}{
		{[]string{"gh"}, true},
		{[]string{"ig", "gh"}, true},
		{[]string{"ig"}, false},
		{[]string{"gh-pending"}, false},
		{nil, false},
	} {
		if got := githubSeed(c, tc.ids); got != tc.want {
			t.Errorf("%v: got %v want %v", tc.ids, got, tc.want)
		}
	}
}
