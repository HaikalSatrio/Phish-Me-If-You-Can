package report

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// The owner's own name read from a caption ("I'm Haikal Satrio Dewandaru") is
// identity material, not someone close to them, so it stays out of the
// "People close to you" group and gets a group of its own.
func TestPostsKeepsTheOwnersOwnNameOutOfPeopleCloseToYou(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Haikal Satrio Dewandaru", Relation: "identity", Useful: true, Source: domain.CaptionFromModel},
		{ID: "f2", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Dina Putri", Relation: "best friend", Useful: true, Source: domain.CaptionFromModel},
	}
	p := Posts(c)
	var persons, identity []string
	for _, g := range p.Groups {
		switch g.Kind {
		case domain.CaptionPerson:
			for _, it := range g.Items {
				persons = append(persons, it.Value)
			}
		case identityKind:
			for _, it := range g.Items {
				identity = append(identity, it.Value)
			}
		}
	}
	if len(persons) != 1 || persons[0] != "Dina Putri" {
		t.Fatalf("people close to you: %v", persons)
	}
	if len(identity) != 1 || identity[0] != "Haikal Satrio Dewandaru" {
		t.Fatalf("your own name: %v", identity)
	}
	if p.Groups[0].Kind != identityKind {
		t.Fatalf("the owner's name should lead the reading: %+v", p.Groups)
	}
}
