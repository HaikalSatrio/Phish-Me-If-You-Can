package scoring

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/clues"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func held(r domain.Report, value string) string {
	for _, h := range r.HeldFacts {
		if domain.FactKey(h.Category, h.Value) == domain.FactKey(h.Category, value) {
			return h.Reason
		}
	}
	return ""
}

func counted(r domain.Report, category, value string) bool {
	for _, f := range r.DerivedFacts {
		if f.Category == category && domain.FactKey(category, f.Value) == domain.FactKey(category, value) {
			return true
		}
	}
	return false
}

// A number next to the name on a page that is not the subject's own profile
// may belong to someone else, so it waits for the subject's answer.
func TestContactsAwayFromTheProfileWaitForTheSubject(t *testing.T) {
	c, p := derivedFixture(t)
	c.Candidates[0].ProfileURL = "https://www.facebook.com/groups/1/posts/2/"
	text := c.Evidence[len(c.Evidence)-1]
	text.ID, text.Value = "kevin-post", "Info lomba: hubungi Kevin Example di 0813 5555 6666 ya"
	c.Evidence = append(c.Evidence, text)

	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if counted(r, "phone", "081355556666") || held(r, "081355556666") != "needs_confirmation" {
		t.Fatalf("an unconfirmed number was scored: derived %+v held %+v", r.DerivedFacts, r.HeldFacts)
	}

	at := "2026-12-01T00:00:00Z"
	c.FactReviews = []domain.FactReview{{Category: "phone", Value: "+62 813-5555-6666", Decision: "MINE", At: at, Reason: "my number"}}
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if !counted(r, "phone", "081355556666") {
		t.Fatalf("a confirmed number was not scored: %+v", r.HeldFacts)
	}

	// "Not mine" keeps an observed fact out too, and the answer can be taken back.
	c.FactReviews = append(c.FactReviews, domain.FactReview{Category: "email", Value: "Kevin@Example.org", Decision: "NOT_MINE", At: at, Reason: "old work address of someone else"})
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if held(r, "kevin@example.org") != "not_mine" {
		t.Fatalf("not-mine email still scored: %+v", r.HeldFacts)
	}
	for _, id := range r.Dimensions["contactability"].EvidenceIDs {
		if id == "kevin-3" {
			t.Fatal("not-mine email still counts as a way to reach the subject")
		}
	}
	c.FactReviews = append(c.FactReviews, domain.FactReview{Category: "email", Value: "kevin@example.org", Decision: "PENDING", At: at, Reason: "undo"})
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if held(r, "kevin@example.org") != "" {
		t.Fatal("a withdrawn answer still holds the fact back")
	}
}

func TestOldEventsGoStaleButLastingTiesDoNot(t *testing.T) {
	for _, tc := range []struct {
		value     string
		collected int
		after     int
		want      bool
	}{
		{"TECHCOMFEST 2015", 2026, 2, true},
		{"TECHCOMFEST 2024", 2026, 2, false},
		{"Juara 2 Lomba 2016-2025", 2026, 2, false},
		{"Example community conference", 2026, 2, false},
		{"TECHCOMFEST 2015", 0, 2, false},
		{"SMP Nasional Satu 2015", 2026, 0, false},
		{"Kelas 2030", 2026, 2, false},
	} {
		if got := stale(tc.value, tc.collected, tc.after); got != tc.want {
			t.Errorf("stale(%q, %d, %d) = %v, want %v", tc.value, tc.collected, tc.after, got, tc.want)
		}
	}
}

// An event named without a year is only as old as the post that named it.
func TestPostDateMakesAnUndatedEventStale(t *testing.T) {
	for _, tc := range []struct {
		published string
		collected int
		after     int
		want      bool
	}{
		{"2016-09-28T12:00:00Z", 2026, 2, true},
		{"2025-11-17T12:00:00Z", 2026, 2, false},
		{"", 2026, 2, false},
		{"2026-01-01T00:00:00Z", 0, 2, false},
		{"2026-01-01T00:00:00Z", 2026, 0, false},
	} {
		if got := postStale(tc.published, tc.collected, tc.after); got != tc.want {
			t.Errorf("postStale(%q, %d, %d) = %v, want %v", tc.published, tc.collected, tc.after, got, tc.want)
		}
	}
}

// A public figure's school on their encyclopedia page, or a hobby in three
// newspapers, is known to everyone: it makes no message sound like it comes
// from someone close. Details few pages carry still count.
func TestWidelyPublishedDetailsAreCommonKnowledge(t *testing.T) {
	c, p := derivedFixture(t)
	page := func(id, url, text string) {
		cand := c.Candidates[0]
		cand.ID, cand.ProfileURL, cand.Decision, cand.Confidence = id, url, "PENDING", 0.2
		cand.DisplayName, cand.Label, cand.Username = "", "", ""
		c.Candidates = append(c.Candidates, cand)
		e := c.Evidence[0]
		e.ID, e.CandidateID, e.Type, e.Value, e.SupersededBy = id+"-title", id, "page_title", text, ""
		c.Evidence = append(c.Evidence, e)
	}
	page("wiki", "https://id.wikipedia.org/wiki/Kevin_Example", "Kevin Example adalah pemanjat. Ia lulus dari SMA Negeri 8 Jakarta.")
	page("news-1", "https://www.kompas.com/a/1", "Kevin Example Juara Bouldering Nasional - Kompas.com")
	page("news-2", "https://sport.detik.com/b/2", "Kevin Example, atlet bouldering asal Jakarta")

	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if held(r, "SMA Negeri 8 Jakarta") != "common_knowledge" || counted(r, "education", "SMA Negeri 8 Jakarta") {
		t.Fatalf("a school on the encyclopedia page still counts: derived %+v held %+v", r.DerivedFacts, r.HeldFacts)
	}
	for _, h := range r.HeldFacts {
		if h.Reason == "common_knowledge" && (len(h.Outlets) != 1 || h.Outlets[0] != "wikipedia.org") {
			t.Fatalf("common knowledge without the site that published it: %+v", h)
		}
	}
	// An article found about someone with the name does not make them famous;
	// one they confirm is about them does.
	if len(r.PublishedOn) != 0 {
		t.Fatalf("unconfirmed pages put the subject in the public eye: %v", r.PublishedOn)
	}
	c.Candidates[len(c.Candidates)-3].Decision = "CONFIRM"
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if len(r.PublishedOn) != 1 || r.PublishedOn[0] != "wikipedia.org" {
		t.Fatalf("a confirmed encyclopedia page about the subject: %v", r.PublishedOn)
	}
	// Two news sites are not yet everyone.
	if !counted(r, "hobby", "Bouldering") {
		t.Fatalf("a hobby in two articles was set aside: %+v", r.HeldFacts)
	}
	// A headline that starts with the name is still not the subject's own
	// page, even when the operator confirmed the article is about them.
	confirmed := c
	confirmed.Candidates = append([]domain.Candidate(nil), c.Candidates...)
	for i := range confirmed.Candidates {
		if id := confirmed.Candidates[i].ID; id == "wiki" || id == "news-1" {
			confirmed.Candidates[i].Decision = "CONFIRM"
		}
	}
	read := 0
	for _, cl := range clues.Extract(confirmed) {
		if cl.CandidateID == "wiki" || cl.CandidateID == "news-1" {
			read++
			if cl.Scope == clues.ScopeProfile {
				t.Fatalf("a news or encyclopedia page was read as the subject's profile: %+v", cl)
			}
		}
	}
	if read == 0 {
		t.Fatal("nothing was read next to the name on the confirmed articles")
	}

	// A third site makes it common; an article about another Kevin does not.
	page("news-3", "https://www.cnnindonesia.com/c/3", "Bouldering jadi olahraga favorit Mira Example")
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if !counted(r, "hobby", "Bouldering") {
		t.Fatal("an article that does not name the subject counted toward common knowledge")
	}
	page("news-4", "https://www.tribunnews.com/d/4", "Hobi Kevin Example: bouldering setiap akhir pekan")
	if r, err = Calculate(c, p); err != nil {
		t.Fatal(err)
	}
	if held(r, "Bouldering") != "common_knowledge" {
		t.Fatalf("a hobby in three newspapers still counts: %+v", r.DerivedFacts)
	}
}

// A useful detail read from the subject's own post becomes a clue of their
// profile with the post as evidence; a vague one does not.
func TestUsefulCaptionDetailsBecomeProfileClues(t *testing.T) {
	fact := func(kind, value string, useful bool) domain.CaptionFact {
		return domain.CaptionFact{ID: "cap-" + value, CandidateID: "ig", EvidenceID: "ig-post", PostURL: "https://www.instagram.com/p/K1/", Kind: kind, Value: value, Quote: "latihan " + value, Useful: useful, Source: domain.CaptionFromModel}
	}
	c := domain.Case{CaptionFacts: []domain.CaptionFact{fact("hobby", "memancing", true), fact("workplace", "Kedai Kopi Contoh", true), fact("hobby", "rebahan", false), fact("place", "Senayan", true)}}
	got := map[string]string{}
	for _, cl := range captionClues(c) {
		if cl.Rule != "caption-model" || cl.Scope != "profile" || len(cl.EvidenceIDs) != 1 || cl.EvidenceIDs[0] != "ig-post" {
			t.Fatalf("caption clue without its post: %+v", cl)
		}
		got[cl.Value] = cl.Kind
	}
	if len(got) != 3 || got["memancing"] != "hobby" || got["Kedai Kopi Contoh"] != "workplace" || got["Senayan"] != "place_visited" {
		t.Fatalf("caption clues = %v", got)
	}
}

// A place read from a caption is a residence only when the text says the
// subject lives there; a trip, a shop or a post's location tag is somewhere
// they visited.
func TestCaptionPlaceIsResidenceOnlyWhenStated(t *testing.T) {
	fact := func(value, relation string) domain.CaptionFact {
		return domain.CaptionFact{ID: "cap-" + value, CandidateID: "ig", EvidenceID: "ig-post", Kind: domain.CaptionPlace, Value: value, Relation: relation, Quote: value, Useful: true, Source: domain.CaptionFromModel}
	}
	c := domain.Case{CaptionFacts: []domain.CaptionFact{
		fact("Nara, Japan", "visited"),
		fact("Secret Sushi, Jakarta", "tagged as the post's location"),
		fact("Tokyo", "place"),
		fact("Bekasi", "lives in"),
	}}
	got := map[string]string{}
	for _, cl := range captionClues(c) {
		got[cl.Value] = cl.Kind
	}
	want := map[string]string{
		"Nara, Japan":           "place_visited",
		"Secret Sushi, Jakarta": "place_visited",
		"Tokyo":                 "place_visited",
		"Bekasi":                "location_label",
	}
	if len(got) != len(want) {
		t.Fatalf("clues %v, want %v", got, want)
	}
	for value, kind := range want {
		if got[value] != kind {
			t.Errorf("%s: %q, want %q", value, got[value], kind)
		}
	}
}

// A small model reads an event's organizer as a workplace and a campus as a
// place; the score must not count those readings as the subject's.
func TestCaptionOrganizersAreNotTheSubjectsWork(t *testing.T) {
	post := "Saya siap menjadi bagian dari HOLOGY 9.0 yang diselenggarakan oleh Fakultas Ilmu Komputer Universitas Brawijaya. Kompetisi oleh @techcomfest. I'm Haikal from Binus University."
	fact := func(kind, value string) domain.CaptionFact {
		return domain.CaptionFact{ID: "cap-" + value, CandidateID: "ig", EvidenceID: "ig-post", Kind: kind, Value: value, Quote: value, Useful: true, Source: domain.CaptionFromModel}
	}
	c := domain.Case{
		Evidence:     []domain.Evidence{{ID: "ig-post", CandidateID: "ig", Type: "instagram_post", Value: post}},
		CaptionFacts: []domain.CaptionFact{fact("workplace", "Fakultas Ilmu Komputer Universitas Brawijaya"), fact("workplace", "@techcomfest"), fact("place", "Binus University"), fact("workplace", "Kedai Kopi Contoh")},
	}
	got := map[string]string{}
	for _, cl := range captionClues(c) {
		got[cl.Value] = cl.Kind
	}
	want := map[string]string{"Binus University": "education", "Kedai Kopi Contoh": "workplace"}
	if len(got) != len(want) {
		t.Fatalf("clues %v, want %v", got, want)
	}
	for value, kind := range want {
		if got[value] != kind {
			t.Errorf("%s: %q, want %q", value, got[value], kind)
		}
	}
}
