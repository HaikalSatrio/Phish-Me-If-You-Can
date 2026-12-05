package report

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// The owner's own name read from a caption ("I'm Haikal Satrio Dewandaru") is
// identity material, not someone close to them, so it stays out of the
// "People close to you" group.
func TestPostsKeepsTheOwnersOwnNameOutOfPeopleCloseToYou(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Haikal Satrio Dewandaru", Relation: "identity", Useful: true, Source: domain.CaptionFromModel},
		{ID: "f2", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Dina Putri", Relation: "best friend", Useful: true, Source: domain.CaptionFromModel},
	}
	p := Posts(c)
	var persons []string
	for _, g := range p.Groups {
		if g.Kind == domain.CaptionPerson {
			for _, it := range g.Items {
				persons = append(persons, it.Value)
			}
		}
	}
	if len(persons) != 1 || persons[0] != "Dina Putri" {
		t.Fatalf("people close to you: %v", persons)
	}
}
