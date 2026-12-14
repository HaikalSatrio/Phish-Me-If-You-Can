package graph

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// A person named in the subject's own posts is one node with the names used
// for them, the typed tie and the post dates, linked to the account that
// named them — not two loose mention facts.
func TestPeopleBecomeEntities(t *testing.T) {
	c := domain.Case{
		Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM", ProfileURL: "https://www.instagram.com/nadia/"}},
		CaptionFacts: []domain.CaptionFact{
			{ID: "f1", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "rudy", Relation: "partner", Useful: true, Source: domain.CaptionFromModel, PostURL: "https://www.instagram.com/p/CrTSrldPTGV/"},
			{ID: "f2", CandidateID: "ig", EvidenceID: "e2", Kind: domain.CaptionPerson, Value: "@hieronimusrudy", Relation: "partner", Useful: true, Source: domain.CaptionFromModel, PostURL: "https://www.instagram.com/p/Cz769HjvSAT/"},
		},
	}
	g := Build(c, Options{Policy: testPolicy})
	if g.Summary.People != 1 {
		t.Fatalf("people summary: %+v", g.Summary)
	}
	var person *Node
	for i := range g.Nodes {
		if g.Nodes[i].Kind == "person" {
			person = &g.Nodes[i]
		}
	}
	if person == nil {
		t.Fatalf("no person node: %+v", g.Nodes)
	}
	if person.Label != "Rudy (@hieronimusrudy)" || person.Type != "partner" || person.Category != "social" {
		t.Fatalf("person node: %+v", person)
	}
	if len(person.Aliases) != 1 || person.Aliases[0] != "@hieronimusrudy" {
		t.Fatalf("aliases: %+v", person.Aliases)
	}
	if person.FirstDate != "2023-04-21" || person.LastDate != "2023-11-22" {
		t.Fatalf("dates: %+v", person)
	}
	if len(person.Accounts) != 1 || person.Accounts[0] != "account:ig" {
		t.Fatalf("account link: %+v", person.Accounts)
	}
	found := false
	for _, e := range g.Edges {
		if e.From == "account:ig" && e.To == person.ID && e.Kind == "knows" && e.Basis == "partner: partner" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no knows edge: %+v", g.Edges)
	}
}
