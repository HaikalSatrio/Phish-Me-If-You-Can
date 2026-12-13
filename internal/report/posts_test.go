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

// A person described both as a partner and as a child keeps the family tie,
// and the handle that spells the same name is one row, not two.
func TestPostsPrefersTheFamilyRelationAndFoldsTheHandle(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Asher", Relation: "partner", Use: "scammer could pretend to be Asher", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
		{ID: "f2", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Asher", Relation: "child", Use: "scammer could pretend to be Asher's parent", Useful: true, Source: domain.CaptionFromModel, PostURL: "p2"},
		{ID: "f3", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@asherhikaru", Relation: "person", Useful: true, Source: domain.CaptionFromModel, PostURL: "p3"},
		{ID: "f4", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@b_ivana", Relation: "person", Useful: true, Source: domain.CaptionFromModel, PostURL: "p4"},
	}
	p := Posts(c)
	var people *PostGroup
	for i := range p.Groups {
		if p.Groups[i].Kind == domain.CaptionPerson {
			people = &p.Groups[i]
		}
	}
	if people == nil {
		t.Fatalf("no people group: %+v", p.Groups)
	}
	if len(people.Items) != 2 {
		t.Fatalf("people: %+v", people.Items)
	}
	first := people.Items[0]
	if first.Value != "Asher (@asherhikaru)" || first.Relation != "child" ||
		first.Use != "scammer could pretend to be Asher's parent" || first.Posts != 3 {
		t.Fatalf("the one Asher row: %+v", first)
	}
}

// A relation is judged across every post naming the person: a wedding or
// anniversary caption makes the partner reading beat "bapak", which one travel
// caption used for a husband.
func TestPostsJudgesARelationAcrossThePosts(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.Evidence = []domain.Evidence{
		{ID: "e1", CandidateID: "ig", Type: "instagram_post", Status: "OBSERVED", Value: `{"caption":"sebagai pengingat buat bapak @rudycontoh kalo terakhir liburan itu udah 1 tahun lalu"}`},
		{ID: "e2", CandidateID: "ig", Type: "instagram_post", Status: "OBSERVED", Value: `{"caption":"one year already from this moment @rudycontoh #latepost #first #weddinganniversary"}`},
	}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "@rudycontoh", Relation: "father", Use: "scammer could pretend to be the father", Useful: true, Source: domain.CaptionFromModel, PostURL: "u1"},
		{ID: "f2", CandidateID: "ig", EvidenceID: "e2", Kind: domain.CaptionPerson, Value: "@rudycontoh", Relation: "partner", Use: "scammer could pretend to be the partner", Useful: true, Source: domain.CaptionFromModel, PostURL: "u2"},
		{ID: "f3", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "@ayahcontoh", Relation: "father", Use: "scammer could pretend to be the father", Useful: true, Source: domain.CaptionFromModel, PostURL: "u1"},
	}
	p := Posts(c)
	var people *PostGroup
	for i := range p.Groups {
		if p.Groups[i].Kind == domain.CaptionPerson {
			people = &p.Groups[i]
		}
	}
	if people == nil {
		t.Fatalf("no people group: %+v", p.Groups)
	}
	got := map[string]PostItem{}
	for _, it := range people.Items {
		got[it.Value] = it
	}
	if got["@rudycontoh"].Relation != "partner" {
		t.Fatalf("husband still labelled %q: %+v", got["@rudycontoh"].Relation, got["@rudycontoh"])
	}
	if got["@ayahcontoh"].Relation != "father" {
		t.Fatalf("a father without wedding context changed: %+v", got["@ayahcontoh"])
	}
}

// A handle is only the same person as a name when the handle spells the whole
// name out, not when it merely starts with it.
func TestPostsKeepsAHandleThatOnlyStartsWithAName(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Dina", Relation: "friend", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
		{ID: "f2", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@dinarp", Relation: "friend", Useful: true, Source: domain.CaptionFromModel, PostURL: "p2"},
	}
	p := Posts(c)
	for _, g := range p.Groups {
		if g.Kind != domain.CaptionPerson {
			continue
		}
		if len(g.Items) != 2 {
			t.Fatalf("a starting handle was folded into a name: %+v", g.Items)
		}
	}
}

// A person is only matched where their whole name or handle appears: "Ana"
// must not borrow the wedding wording of a post about "banana".
func TestPostsMatchesTheWholeNameForSpouseContext(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.Evidence = []domain.Evidence{
		{ID: "e1", CandidateID: "ig", Type: "instagram_post", Status: "OBSERVED", Value: `{"caption":"beli banana dan cerita soal suami orang"}`},
		{ID: "e2", CandidateID: "ig", Type: "instagram_post", Status: "OBSERVED", Value: `{"caption":"Budi dan suamiku #couplelife"}`},
	}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "Ana", Relation: "father", Use: "scammer could pretend to be the father", Useful: true, Source: domain.CaptionFromModel, PostURL: "u1"},
		{ID: "f2", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "Ana", Relation: "partner", Use: "scammer could pretend to be the partner", Useful: true, Source: domain.CaptionFromModel, PostURL: "u1"},
		{ID: "f3", CandidateID: "ig", EvidenceID: "e2", Kind: domain.CaptionPerson, Value: "Budi", Relation: "father", Use: "scammer could pretend to be the father", Useful: true, Source: domain.CaptionFromModel, PostURL: "u2"},
		{ID: "f4", CandidateID: "ig", EvidenceID: "e2", Kind: domain.CaptionPerson, Value: "Budi", Relation: "partner", Use: "scammer could pretend to be the partner", Useful: true, Source: domain.CaptionFromModel, PostURL: "u2"},
	}
	p := Posts(c)
	got := map[string]PostItem{}
	for _, g := range p.Groups {
		if g.Kind != domain.CaptionPerson {
			continue
		}
		for _, it := range g.Items {
			got[it.Value] = it
		}
	}
	if got["Ana"].Relation != "father" {
		t.Fatalf("a name inside another word borrowed a wedding: %+v", got["Ana"])
	}
	if got["Budi"].Relation != "partner" {
		t.Fatalf("a husband named whole was not recognised: %+v", got["Budi"])
	}
}

// The read counts are kept across all profiles, so the status sums each kind
// of reading into one sentence and asks for another Deep Search only once.
func TestReadingStatusSumsReadsAcrossProfiles(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{
		{ID: "ig", Decision: "CONFIRM"}, {ID: "web1", Decision: "CONFIRM"},
		{ID: "web2", Decision: "CONFIRM"}, {ID: "old", Decision: "CONFIRM"},
		{ID: "other", Decision: "REJECT"},
	}}
	c.CaptionReads = []domain.CaptionRead{
		{CandidateID: "ig", Status: "PARTIAL", Posts: 181, ReadPosts: []string{"p1", "p2"}},
		{CandidateID: "web1", Source: "pages", Status: "PARTIAL", Posts: 1, ReadEvidence: []string{"e1", "e2", "e3"}},
		{CandidateID: "web2", Source: "pages", Status: "DONE", Posts: 3, ReadEvidence: []string{"e4"}},
		{CandidateID: "old", Source: "pages", Status: "SKIPPED", Posts: 2},
		{CandidateID: "other", Source: "pages", Status: "DONE", Posts: 50},
	}
	confirmed := map[string]bool{"ig": true, "web1": true, "web2": true, "old": true}
	got := readingStatus(c, confirmed)
	want := "181 posts collected; the local model has read 2 captions in total. " +
		"4 pages collected about this person from 2 profiles; the local model has read 4 pages. " +
		"2 pages collected about this person; the pages were not read, because no local model is set up. " +
		"Run Deep Search again to read the rest."
	if got != want {
		t.Fatalf("status:\n got %q\nwant %q", got, want)
	}

	done := domain.Case{CaptionReads: []domain.CaptionRead{{CandidateID: "ig", Status: "DONE", Posts: 1, ReadPosts: []string{"p1"}}}}
	if got := readingStatus(done, map[string]bool{"ig": true}); got != "1 post collected; the local model has read 1 caption in total." {
		t.Fatalf("finished reading: %q", got)
	}
}
