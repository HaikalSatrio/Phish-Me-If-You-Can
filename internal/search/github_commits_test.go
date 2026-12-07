package search

import (
	"context"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

type recordingCollector struct {
	result  collector.Result
	queries []collector.Query
}

func (f *recordingCollector) Collect(_ context.Context, q collector.Query) collector.Result {
	f.queries = append(f.queries, q)
	return f.result
}

// A commit email reaches the case as ordinary email evidence of the GitHub
// candidate, with the commit as its source, and passes case validation.
func TestGitHubCommitEmailBecomesEmailEvidence(t *testing.T) {
	var cfg Config
	if err := storage.Read("../../configs/collector-v1.json", &cfg); err != nil {
		t.Fatal(err)
	}
	proof := collector.FactSource{URL: "https://github.com/mira-example/orbit-notes/commit/a1", RequestURL: "https://api.github.com/repos/mira-example/orbit-notes/commits?author=mira-example&per_page=30", ObservedAt: "2026-12-07T01:02:03Z", ResponseSHA256: strings.Repeat("b", 64), Rule: "github-commit-email-v1"}
	p := collector.Profile{Key: "web-gh", Platform: "github", URL: "https://github.com/mira-example", SourceURL: "https://github.com/mira-example", Login: "mira-example", Name: "Mira Example",
		Facts:       []collector.Fact{{Type: "email", Value: "mira@orbit.example"}},
		FactSources: map[string]collector.FactSource{"email\x00mira@orbit.example": proof}}
	f := &recordingCollector{result: collector.Result{Status: "SUCCESS", Requests: 4, Profiles: []collector.Profile{p}}}
	c, err := Run(context.Background(), f, Input{Provider: "web", URL: "https://github.com/mira-example", GitHubCommits: true}, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.queries) != 1 || !f.queries[0].GitHubCommits {
		t.Fatalf("GitHubCommits not passed to the collector: %+v", f.queries)
	}
	found := false
	for _, e := range c.Evidence {
		if e.Type == "email" && e.Value == "mira@orbit.example" {
			found = true
			s := e.Sources[0]
			if s.URL != proof.URL || s.Rule != proof.Rule || s.ResponseSHA256 != proof.ResponseSHA256 || s.RequestURL != proof.RequestURL || e.Status != "OBSERVED" {
				t.Fatalf("commit email provenance: %+v", s)
			}
		}
	}
	if !found {
		t.Fatalf("commit email missing from evidence: %+v", c.Evidence)
	}
}
