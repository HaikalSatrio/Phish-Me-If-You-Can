package graph

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func TestDerivedCluesFromMetadata(t *testing.T) {
	src := []domain.Source{{URL: "https://example.org/a"}}
	c := domain.Case{
		Target: domain.Target{ID: "t", Name: "Mira Example Putri"},
		Candidates: []domain.Candidate{
			{ID: "a", ProfileURL: "https://example.org/a", Confidence: 0.6, Decision: "CONFIRM"},
			{ID: "b", ProfileURL: "https://example.org/b", Confidence: 0.6},
		},
		Evidence: []domain.Evidence{
			{ID: "a1", CandidateID: "a", Type: "search_snippet", Value: "Mira Example Putri. Cyber Security Student at Orbit University | CTF Player @ KILAT", Status: "OBSERVED", Confidence: 0.9, Discoverability: 0.7, Sources: src},
			{ID: "b1", CandidateID: "b", Type: "search_title", Value: "Mira Example Putri - CTF Player @ KILAT", Status: "OBSERVED", Confidence: 0.8, Sources: src},
		},
		Relations: []domain.Relation{
			{ID: "r1", CandidateID: "a", Kind: "education", Organization: "Orbit University", Role: "Cyber Security Student", EvidenceID: "a1"},
		},
	}
	g := Build(c, Options{Policy: testPolicy, IncludeUnconfirmed: true})
	var kilat *Node
	for i, n := range g.Nodes {
		if n.Label == "KILAT" {
			kilat = &g.Nodes[i]
		}
		if n.Status == "DERIVED" && (n.Label == "Orbit University" || n.Label == "Cyber Security Student") {
			t.Fatalf("clue repeated a claim already on the account: %+v", n)
		}
	}
	if kilat == nil || kilat.Status != "DERIVED" || len(kilat.Accounts) != 2 || kilat.Quote == "" || kilat.Rule == "" || kilat.Scope == "" {
		t.Fatalf("derived clue missing, unshared or without provenance: %+v", kilat)
	}
	if kilat.Confidence > 0.5 {
		t.Fatalf("derived clue must be weaker than its observation: %+v", kilat)
	}
	if g.Summary.DerivedFacts == 0 || g.Summary.Excluded["clue_already_claimed"] == 0 {
		t.Fatalf("summary does not count clues: %+v", g.Summary)
	}
	derivedEdge := false
	for _, e := range g.Edges {
		if e.To == kilat.ID && e.Kind == "suggests" {
			derivedEdge = true
		}
	}
	if !derivedEdge {
		t.Fatal("derived clue edge not marked as suggests")
	}
	confirmed := Build(c, Options{Policy: testPolicy})
	for _, n := range confirmed.Nodes {
		if n.Label == "KILAT" && len(n.Accounts) != 1 {
			t.Fatalf("unconfirmed account leaked into confirmed graph: %+v", n)
		}
	}
	observed := Build(c, Options{Policy: testPolicy, IncludeUnconfirmed: true, ObservedOnly: true})
	if observed.Summary.DerivedFacts != 0 {
		t.Fatalf("ObservedOnly kept clues: %+v", observed.Summary)
	}
}
