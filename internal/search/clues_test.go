package search

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

type clueCollector struct {
	queries []collector.Query
	result  collector.Result
}

func (c *clueCollector) Collect(_ context.Context, q collector.Query) collector.Result {
	c.queries = append(c.queries, q)
	return c.result
}

func TestSearchCluesPersistWithoutBecomingProfileEvidence(t *testing.T) {
	var cfg Config
	if err := storage.Read("../../configs/collector-v1.json", &cfg); err != nil {
		t.Fatal(err)
	}
	f := &clueCollector{result: collector.Result{Status: "SUCCESS", Requests: 1, Profiles: []collector.Profile{{Key: "synthetic-mira", URL: "https://profiles.example.org/mira", SourceURL: "https://index.example/", Facts: []collector.Fact{{Type: "search_title", Value: "Mira Chen"}}}}}}
	first, err := Run(context.Background(), f, Input{Name: "Mira Chen", Email: "mira@EXAMPLE.ORG", Organizations: []string{"Orbit Labs"}, DiscoverAccounts: true}, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "saved.json")
	if err := storage.WriteNew(path, first); err != nil {
		t.Fatal(err)
	}
	var saved domain.Case
	if err := storage.Read(path, &saved); err != nil {
		t.Fatal(err)
	}
	second, err := Run(context.Background(), f, Input{Organizations: []string{"Cedar Community"}}, cfg, &saved)
	if err != nil {
		t.Fatal(err)
	}
	q := f.queries[1]
	if q.Email != "mira@example.org" || !q.DiscoverAccounts || !reflect.DeepEqual(q.Organizations, []string{"Orbit Labs", "Cedar Community"}) || len(saved.Search.Organizations) != 1 {
		t.Fatalf("clues lost or prior snapshot changed: %+v", q)
	}
	third, err := Run(context.Background(), f, Input{DiscoverAccountsSet: true, DiscoverAccounts: false}, cfg, &second)
	if err != nil || third.Search.DiscoverAccounts || f.queries[2].DiscoverAccounts {
		t.Fatalf("explicit disable ignored: %v", err)
	}
	for _, e := range first.Evidence {
		if e.Type == "email" || e.Type == "workplace" || e.Type == "organization" {
			t.Fatalf("input hint became source evidence: %+v", e)
		}
	}
	var policy domain.Policy
	if err := storage.Read("../../configs/experimental-v1.json", &policy); err != nil {
		t.Fatal(err)
	}
	report, err := scoring.Calculate(first, policy)
	if err != nil || report.PES != nil || first.Candidates[0].Decision != "PENDING" || !first.Candidates[0].RequiresReview {
		t.Fatalf("hints scored or accepted identity: %+v %v", report, err)
	}
	before := len(f.queries)
	if _, err := Run(context.Background(), f, Input{Email: "other@example.org"}, cfg, &first); err == nil || len(f.queries) != before {
		t.Fatal("email target changed during resume")
	}
}

func TestInvalidCluesAndUnsupportedSourcesDoNotCallCollector(t *testing.T) {
	var cfg Config
	if err := storage.Read("../../configs/collector-v1.json", &cfg); err != nil {
		t.Fatal(err)
	}
	f := &clueCollector{}
	for _, input := range []Input{
		{Email: "mira@example.org OR site:evil.test"}, {Organizations: []string{"Orbit Labs"}},
		{Name: "Mira", Organizations: []string{"bad\nvalue"}}, {Name: "Mira", Email: "mira@example.org", Provider: "github"},
		{Name: "Mira", DiscoverAccounts: true, Provider: "url"},
	} {
		if _, err := Run(context.Background(), f, input, cfg, nil); err == nil || len(f.queries) != 0 {
			t.Fatalf("invalid clue reached collector: %+v", input)
		}
	}
}

func TestLinkedAccountReviewRetainsOriginEvidenceWithoutConfirmation(t *testing.T) {
	var cfg Config
	if err := storage.Read("../../configs/collector-v1.json", &cfg); err != nil {
		t.Fatal(err)
	}
	links := `[{"url":"https://instagram.com/mira_alt","reason":"explicit public account self-link; ownership unverified"}]`
	f := &clueCollector{result: collector.Result{Status: "SUCCESS", Requests: 2, Profiles: []collector.Profile{
		{Key: "parent", URL: "https://mira.example/", SourceURL: "https://mira.example/", Rule: "synthetic-page-v1", ResponseSHA256: strings.Repeat("a", 64), Facts: []collector.Fact{{Type: "profile_links", Value: links}}},
		{Key: "linked", URL: "https://instagram.com/mira_alt", SourceURL: "https://instagram.com/mira_alt", LinkedFrom: "https://mira.example/", DiscoveryBasis: "explicit public account self-link; ownership unverified", Facts: []collector.Fact{{Type: "page_title", Value: "Mira Chen (@mira_alt)"}}},
	}}}
	c, err := Run(context.Background(), f, Input{Provider: "web", URL: "https://mira.example/", DiscoverAccounts: true}, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = evidence.Normalize(c); err != nil {
		t.Fatal(err)
	}
	cards := identity.Cards(c)
	if len(cards) != 2 || cards[1].LinkedFrom != "https://mira.example/" || len(cards[1].LinkEvidence) != 1 || cards[1].LinkEvidence[0].EvidenceID != "parent-profile_links" || cards[1].LinkEvidence[0].Sources[0].ResponseSHA256 != strings.Repeat("a", 64) {
		t.Fatalf("link proof missing from review: %+v", cards)
	}
	for _, candidate := range c.Candidates {
		if candidate.Decision != "PENDING" || !candidate.RequiresReview {
			t.Fatal("self-link confirmed identity automatically")
		}
	}
}

func TestLinkedAccountDemoStaysReviewOnly(t *testing.T) {
	var c domain.Case
	if err := storage.Read("../../fixtures/linked-accounts-demo.json", &c); err != nil {
		t.Fatal(err)
	}
	if _, err := evidence.Normalize(c); err != nil {
		t.Fatal(err)
	}
	cards := identity.Cards(c)
	if len(cards) != 3 || len(cards[1].LinkEvidence) != 1 || len(cards[2].LinkEvidence) != 1 {
		t.Fatalf("demo link proof missing: %+v", cards)
	}
	var policy domain.Policy
	if err := storage.Read("../../configs/experimental-v1.json", &policy); err != nil {
		t.Fatal(err)
	}
	r, err := scoring.Calculate(c, policy)
	if err != nil || r.PES != nil {
		t.Fatalf("synthetic unreviewed candidates scored: %+v %v", r, err)
	}
	for _, candidate := range c.Candidates {
		if candidate.Decision != "PENDING" || !candidate.RequiresReview {
			t.Fatal("demo contains an automatically confirmed candidate")
		}
	}
}
