package assessment

import (
	"reflect"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/graph"
)

func TestConfidenceRequiresObservedEvidenceAndIndependentWebsites(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "a", Decision: "CONFIRM", ProfileURL: "https://a.example.com/about"}, {ID: "b", Decision: "CONFIRM", ProfileURL: "https://b.example.com/bio"}}}
	n := graph.Node{Kind: "fact", Type: "email", Category: "contact", Label: "mira@example.org", Status: "OBSERVED", Accounts: []string{"account:a", "account:b"}, EvidenceIDs: []string{"e1", "e2"}, Sources: []string{"https://a.example.com/about", "https://b.example.com/bio"}}
	g := graph.Graph{Nodes: []graph.Node{n}}
	if got := (Heuristic{}).Evaluate(c, g); got.Score != 0 {
		t.Fatalf("same-site repetition inflated confidence: %+v", got)
	}
	c.Candidates[1].ProfileURL = "https://independent.example.org/"
	if got := (Heuristic{}).Evaluate(c, g); got.Score != 35 {
		t.Fatalf("independent shared identifier ignored: %+v", got)
	}
	g.Nodes[0].Status = "DERIVED"
	if got := (Heuristic{}).Evaluate(c, g); got.Score != 0 {
		t.Fatalf("inference inflated confidence: %+v", got)
	}
}

func TestConsolidationSeparatesInferencesAndGeneratesOnlyDefensiveAssessmentsOnRequest(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "a", Decision: "CONFIRM"}, {ID: "b", Decision: "PENDING"}}}
	g := graph.Graph{Nodes: []graph.Node{
		{Kind: "fact", Type: "email", Category: "contact", Label: "mira@example.org", Status: "OBSERVED", EvidenceIDs: []string{"e1"}, Accounts: []string{"account:a"}},
		{Kind: "fact", Type: "location", Category: "routine", Label: "Test City", Status: "DERIVED", EvidenceIDs: []string{"e2"}},
	}}
	out := Build(c, g, nil)
	if len(out.Profiles) != 1 || len(out.Observed) != 1 || len(out.Inferred) != 1 || len(out.Exposures) != 1 {
		t.Fatalf("consolidation mixed evidence: %+v", out)
	}
	if !reflect.DeepEqual(out, Build(c, g, nil)) {
		t.Fatal("output is not deterministic")
	}
	scenarios := (DefensiveScenarios{}).Generate(out)
	if len(scenarios) != 1 || len(scenarios[0].EvidenceIDs) != 1 || scenarios[0].Mitigation == "" {
		t.Fatalf("assessment lacks evidence and mitigation: %+v", scenarios)
	}
}

// A rule-read fact stated next to the subject's name or on their own profile
// is still a public disclosure: it fills the exposure map as well as the
// inference list. A reading from elsewhere on the page is only an inference.
func TestNearNameInferencesStillCountAsExposures(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "a", Decision: "CONFIRM"}}}
	g := graph.Graph{Nodes: []graph.Node{
		{Kind: "fact", Type: "identifier", Category: "identity", Label: "2802459600", Status: "DERIVED", Scope: "near-name", EvidenceIDs: []string{"e1"}, Accounts: []string{"account:a"}},
		{Kind: "fact", Type: "identifier", Category: "identity", Label: "2802400001", Status: "DERIVED", Scope: "page", EvidenceIDs: []string{"e2"}, Accounts: []string{"account:a"}},
		{Kind: "fact", Type: "location", Category: "routine", Label: "Test City", Status: "DERIVED", Scope: "near-name", EvidenceIDs: []string{"e3"}, Accounts: []string{"account:a"}},
	}}
	out := Build(c, g, nil)
	if len(out.Inferred) != 2 || len(out.Exposures) != 2 {
		t.Fatalf("near-name reading did not reach the exposure map: %+v", out)
	}
	for _, e := range out.Exposures {
		if e.EvidenceIDs[0] == "e2" {
			t.Fatal("a page-scope reading became an exposure")
		}
	}
}

func TestRepeatedFieldsKeepAllSourcesWithoutRepeatingOutput(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "a", Decision: "CONFIRM", ProfileURL: "https://first.example.com/"}, {ID: "b", Decision: "CONFIRM", ProfileURL: "https://second.example.org/"}}}
	g := graph.Graph{Nodes: []graph.Node{
		{Kind: "fact", Type: "email", Category: "contact", Label: "mira@example.net", Status: "OBSERVED", Accounts: []string{"account:a"}, EvidenceIDs: []string{"e1"}, Sources: []string{"https://first.example.com/"}},
		{Kind: "fact", Type: "page_email", Category: "contact", Label: "mira@example.net", Status: "OBSERVED", Accounts: []string{"account:b"}, EvidenceIDs: []string{"e2"}, Sources: []string{"https://second.example.org/"}},
	}}
	out := Build(c, g, nil)
	if len(out.Observed) != 1 || len(out.Observed[0].Sources) != 2 || len(out.Correlations) != 1 || out.Confidence.Score != 35 {
		t.Fatalf("repeated fields lost corroboration or duplicated output: %+v", out)
	}
}
