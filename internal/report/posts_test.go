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
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Asher", Relation: "partner", Use: "scammer could pretend to be Asher", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1", PublishedAt: "2024-05-06T10:00:00Z"},
		{ID: "f2", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Asher", Relation: "child", Use: "scammer could pretend to be Asher's parent", Useful: true, Source: domain.CaptionFromModel, PostURL: "p2", PublishedAt: "2022-01-02T10:00:00Z"},
		{ID: "f3", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@asherhikaru", Relation: "person", Useful: true, Source: domain.CaptionFromModel, PostURL: "p3", PublishedAt: "2025-07-08T10:00:00Z"},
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
	if first.Kind != "family" || len(first.Aliases) != 1 || first.Aliases[0] != "@asherhikaru" {
		t.Fatalf("typed tie or alias lost: %+v", first)
	}
	// The posts that named Asher span three years; the row shows the range and
	// the newest sighting, not the first one.
	if first.FirstDate != "2022-01-02" || first.LastDate != "2025-07-08" || first.Date != "2025-07-08" {
		t.Fatalf("date range: %+v", first)
	}
}

// A handle the model only tagged ("person") is the subject's child when the
// post that names it also calls the baby or child by that name: the model
// copies the handle but leaves the tie as a bare tag.
func TestPostsReadsAChildFromTheTaggedPost(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.Evidence = []domain.Evidence{
		{ID: "e1", CandidateID: "ig", Type: "instagram_post", Status: "OBSERVED", Value: `{"caption":"Ketika @asherhikaru masih di dalem perut.. Setelah babynya keluar baru berasa : oh dulu anak segede ini ada didalem perut"}`},
	}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "Asher", Relation: "person", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
		{ID: "f2", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "@asherhikaru", Relation: "person", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
	}
	people := People(c)
	if len(people) != 1 || people[0].Name != "Asher (@asherhikaru)" {
		t.Fatalf("the handle and the name are not one person: %+v", people)
	}
	if people[0].Relation != "anak" || people[0].Kind != "family" {
		t.Fatalf("child tie not read from the post: %+v", people[0])
	}
}

// A stated tie is not overridden by child wording elsewhere in a post, and a
// tagged friend with no child wording stays a bare tag.
func TestPostsDoesNotForceAChildTie(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.Evidence = []domain.Evidence{
		{ID: "e1", CandidateID: "ig", Type: "instagram_post", Status: "OBSERVED", Value: `{"caption":"anak segede ini ikut acara kampus, foto sama @temanbaik dan @dosen"}`},
	}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "@temanbaik", Relation: "best friend", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
		{ID: "f2", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "@dosen", Relation: "person", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
	}
	got := map[string]Person{}
	for _, p := range People(c) {
		got[p.Name] = p
	}
	if got["@temanbaik"].Kind != "friend" {
		t.Fatalf("a stated friendship was changed: %+v", got["@temanbaik"])
	}
	if got["@dosen"].Kind != "" || got["@dosen"].Relation != "person" {
		t.Fatalf("a tagged colleague borrowed the child wording: %+v", got["@dosen"])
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

// Each person carries the kind of tie the posts state, so a reader can group
// family, partners, friends and colleagues without reading the caption wording.
func TestPostsTypesEachPersonByTheirStatedTie(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Rudy", Relation: "suami", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
		{ID: "f2", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Sari", Relation: "mother", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
		{ID: "f3", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Dina", Relation: "best friend", Useful: true, Source: domain.CaptionFromModel, PostURL: "p2"},
		{ID: "f4", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Budi", Relation: "supervisor", Useful: true, Source: domain.CaptionFromModel, PostURL: "p2"},
		{ID: "f5", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@mystery", Relation: "person", Useful: true, Source: domain.CaptionFromModel, PostURL: "p3"},
		{ID: "f6", CandidateID: "ig", Kind: domain.CaptionPlace, Value: "Kyoto", Relation: "visited", Useful: true, Source: domain.CaptionFromModel, PostURL: "p4"},
	}
	p := Posts(c)
	got := map[string]PostItem{}
	for _, g := range p.Groups {
		for _, it := range g.Items {
			got[it.Value] = it
		}
	}
	for value, want := range map[string]string{
		"Rudy": "partner", "Sari": "family", "Dina": "friend", "Budi": "colleague",
		"@mystery": "", "Kyoto": "",
	} {
		if got[value].Kind != want {
			t.Errorf("%s kind = %q, want %q (%+v)", value, got[value].Kind, want, got[value])
		}
	}
}

// An older snapshot stored no date on the caption fact, but the post's own
// permalink says when it was published.
func TestPostsDatesAnItemFromThePostShortcode(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Rudy", Relation: "suami", Useful: true, Source: domain.CaptionFromModel, PostURL: "https://www.instagram.com/p/CrTSrldPTGV/"},
	}
	p := Posts(c)
	if len(p.Groups) != 1 || len(p.Groups[0].Items) != 1 {
		t.Fatalf("groups: %+v", p.Groups)
	}
	it := p.Groups[0].Items[0]
	if it.FirstDate != "2023-04-21" || it.LastDate != "2023-04-21" || it.Date != "2023-04-21" {
		t.Fatalf("date from shortcode: %+v", it)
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

// A handle that ends with the name ("hieronimusrudy" for "Rudy") is the same
// person, and the name the model wrote in lower case is restored.
func TestPostsFoldsANameTheHandleEndsWith(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", EvidenceID: "e1", Kind: domain.CaptionPerson, Value: "rudy", Relation: "partner", Useful: true, Source: domain.CaptionFromModel, PostURL: "p1"},
		{ID: "f2", CandidateID: "ig", EvidenceID: "e2", Kind: domain.CaptionPerson, Value: "@hieronimusrudy", Relation: "partner", Useful: true, Source: domain.CaptionFromModel, PostURL: "p2"},
	}
	people := People(c)
	if len(people) != 1 || people[0].Name != "Rudy (@hieronimusrudy)" || people[0].Posts != 2 {
		t.Fatalf("people: %+v", people)
	}
	if len(people[0].Aliases) != 1 || people[0].Aliases[0] != "@hieronimusrudy" || people[0].Kind != "partner" {
		t.Fatalf("alias or tie lost: %+v", people[0])
	}
	if len(people[0].Accounts) != 1 || people[0].Accounts[0] != "ig" || len(people[0].EvidenceIDs) != 2 {
		t.Fatalf("accounts or evidence lost: %+v", people[0])
	}
}

// A day read from a shortcode is marked as derived, so the reader knows the
// platform did not state it.
func TestPostsMarksADerivedDate(t *testing.T) {
	c := domain.Case{Candidates: []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}}}
	c.CaptionFacts = []domain.CaptionFact{
		{ID: "f1", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Rudy", Relation: "suami", Useful: true, Source: domain.CaptionFromModel, PostURL: "https://www.instagram.com/p/CrTSrldPTGV/"},
		{ID: "f2", CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Sari", Relation: "mother", Useful: true, Source: domain.CaptionFromModel, PostURL: "https://www.instagram.com/p/Cz769HjvSAT/", PublishedAt: "2023-11-22T05:16:55Z"},
	}
	c.Evidence = []domain.Evidence{
		{ID: "e2", CandidateID: "ig", Type: "instagram_post", Status: "OBSERVED", Value: `{"url":"https://www.instagram.com/p/Cz769HjvSAT/","timestamp_status":"KNOWN"}`},
	}
	got := map[string]PostItem{}
	for _, g := range Posts(c).Groups {
		for _, it := range g.Items {
			got[it.Value] = it
		}
	}
	if got["Rudy"].DateStatus != "derived" {
		t.Fatalf("date from a shortcode not marked: %+v", got["Rudy"])
	}
	if got["Sari"].DateStatus != "" {
		t.Fatalf("a stated date was marked derived: %+v", got["Sari"])
	}
}
