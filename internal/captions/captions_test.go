package captions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scenario"
)

func post(n int, caption, location string, tagged ...string) Post {
	return Post{EvidenceID: fmt.Sprintf("ig-%d", n), CandidateID: "mira-ig", URL: fmt.Sprintf("https://www.instagram.com/p/P%d/", n), PublishedAt: fmt.Sprintf("2026-11-%02dT10:00:00Z", 28-n), Caption: caption, Location: location, Tagged: tagged}
}

// A post from another platform's collector is the same shape, so Posts reads it
// alongside Instagram posts and newest-first ordering is cross-platform.
func TestPostsReadsEverySocialPlatform(t *testing.T) {
	bluesky := `{"url":"https://bsky.app/profile/mira.bsky.social/post/3k2one","published_at":"2026-11-25T09:00:00Z","caption":"Kopi pagi di Senayan","location":"","tagged_users":["dina.bsky.social"]}`
	reddit := `{"url":"https://www.reddit.com/r/cscareerquestions/comments/abc/first/","published_at":"2026-11-20T16:00:00Z","caption":"First day at the new job","location":"r/cscareerquestions"}`
	c := domain.Case{Evidence: []domain.Evidence{
		{ID: "b1", CandidateID: "mira", Type: "bluesky_post", Status: "OBSERVED", Value: bluesky},
		{ID: "r1", CandidateID: "mira", Type: "reddit_post", Status: "OBSERVED", Value: reddit},
		{ID: "i1", CandidateID: "mira", Type: "instagram_post", Status: "OBSERVED", Value: `{"url":"https://www.instagram.com/p/P1/","published_at":"2026-11-28T10:00:00Z","caption":"Hari ini di Pantai Kuta"}`},
		{ID: "b2", CandidateID: "mira", Type: "bluesky_post", Status: "OBSERVED", Value: bluesky}, // same post twice
	}}
	got := Posts(c, "mira")
	if len(got) != 3 {
		t.Fatalf("posts = %d, want 3 unique posts", len(got))
	}
	if got[0].EvidenceType != "instagram_post" || got[1].EvidenceType != "bluesky_post" || got[2].EvidenceType != "reddit_post" {
		t.Fatalf("posts are not newest first: %+v", got)
	}
	if got[1].Caption != "Kopi pagi di Senayan" || !reflect.DeepEqual(got[1].Tagged, []string{"dina.bsky.social"}) {
		t.Fatalf("bluesky post fields: %+v", got[1])
	}
	if got[2].Location != "r/cscareerquestions" {
		t.Fatalf("reddit post location: %+v", got[2])
	}
	// A candidate's posts never leak into another candidate's read.
	if other := Posts(c, "budi"); len(other) != 0 {
		t.Fatalf("posts leaked across candidates: %+v", other)
	}
}

func TestPlacesAndCloseAccountsComeFromTags(t *testing.T) {
	posts := []Post{post(1, "", "Pantai Kuta, Bali", "dina.putri", "budi_x"), post(2, "", "", "dina.putri")}
	got := map[string]domain.CaptionFact{}
	for _, f := range FromTags(posts) {
		got[f.Kind+" "+f.Value+" "+f.PostURL] = f
	}
	place := got["place Pantai Kuta, Bali https://www.instagram.com/p/P1/"]
	if !place.Useful || place.Source != domain.CaptionFromLocationTag || place.Quote != "Pantai Kuta, Bali" {
		t.Fatalf("tagged place: %+v", place)
	}
	if f := got["person @dina.putri https://www.instagram.com/p/P1/"]; !f.Useful || !strings.Contains(f.Use, "2 posts") {
		t.Fatalf("an account tagged twice is close to the owner: %+v", f)
	}
	if f := got["person @budi_x https://www.instagram.com/p/P1/"]; f.Useful {
		t.Fatalf("one tag in a group photo is not closeness: %+v", f)
	}
}

func TestTopicsAreTheDetailsSeenMostOften(t *testing.T) {
	f := func(kind, value, url string, useful bool) domain.CaptionFact {
		return domain.CaptionFact{Kind: kind, Value: value, PostURL: url, Useful: useful}
	}
	facts := []domain.CaptionFact{
		f("place", "Kopi Kenangan Senopati", "a", true),
		f("event", "TECHCOMFEST 2026", "a", true), f("event", "Techcomfest 2026", "b", true),
		f("person", "Dina Putri", "a", true), f("person", "Dina Putri", "b", true), f("person", "Dina Putri", "c", true),
		f("hobby", "bouldering", "a", true),
		f("school", "SMA Negeri 8 Jakarta", "a", false),
	}
	if got := Topics(facts, 6); !reflect.DeepEqual(got, []string{"TECHCOMFEST 2026", "Kopi Kenangan Senopati"}) {
		t.Fatalf("topics: %v", got)
	}
}

// fakeModel answers like Ollama's chat endpoint with the given items.
func fakeModel(t *testing.T, items func(captions []string) []map[string]any) (scenario.Config, *int) {
	t.Helper()
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		var in struct {
			Posts []struct{ ID, Caption string } `json:"posts"`
		}
		json.Unmarshal([]byte(req.Messages[1].Content), &in)
		var captions []string
		for _, p := range in.Posts {
			captions = append(captions, p.ID+"|"+p.Caption)
		}
		content, _ := json.Marshal(map[string]any{"items": items(captions)})
		json.NewEncoder(w).Encode(map[string]any{"done": true, "message": map[string]any{"content": string(content)}})
	}))
	t.Cleanup(s.Close)
	return scenario.Config{URL: s.URL, Model: "fake:1b", TimeoutSeconds: 5}, &calls
}

// The model may sort and label details, but a value it did not copy from
// the caption is dropped, and so is a quote that is not in the caption.
func TestModelProposalsMustBeCopiedFromTheCaption(t *testing.T) {
	cfg, calls := fakeModel(t, func([]string) []map[string]any {
		item := func(post, kind, value, quote string) map[string]any {
			return map[string]any{"post": post, "kind": kind, "value": value, "relation": "her sister", "quote": quote, "useful": true, "use": "Pretend to be her sister with a new number."}
		}
		return []map[string]any{
			item("p1", "person", "Kak Rara", "makan malam bareng Kak Rara"),
			item("p1", "place", "Senopati", "makan malam bareng Kak Rara di Senopati"),
			item("p1", "person", "Rara Putri", "makan malam bareng Rara Putri"),
			item("p1", "event", "Kak Rara", "ulang tahun Kak Rara"),
			item("p2", "school", "Mira Example", "Mira Example lulus"),
		}
	})
	posts := []Post{post(1, "Akhirnya makan malam bareng Kak Rara di Senopati 🥹", ""), post(2, "Mira Example lulus dari Universitas Contoh!", ""), post(3, "ok", "")}
	facts, run := Read(context.Background(), cfg, "Mira Example", "mira-ig", posts)
	var values []string
	for _, f := range facts {
		values = append(values, f.Kind+":"+f.Value)
		if f.Source != domain.CaptionFromModel || f.Quote == "" || f.EvidenceID == "" || f.ID == "" {
			t.Fatalf("fact without provenance: %+v", f)
		}
	}
	if !reflect.DeepEqual(values, []string{"person:Kak Rara", "place:Senopati"}) {
		t.Fatalf("kept %v", values)
	}
	if run.Status != "SUCCESS" || run.Read != 2 || run.Posts != 3 || *calls != 1 || len(run.ReadPosts) != 2 {
		t.Fatalf("run: %+v calls %d", run, *calls)
	}

	// A post read once is not read again.
	c := domain.Case{CaptionReads: []domain.CaptionRead{run}}
	if left := Unread(c, posts); len(left) != 1 || left[0].URL != posts[2].URL {
		t.Fatalf("unread posts: %+v", left)
	}
}

func TestWithoutAModelOnlyTagsAreRead(t *testing.T) {
	facts, run := Read(context.Background(), scenario.Config{}, "Mira", "mira-ig", []Post{post(1, "Liburan ke Bali sama keluarga", "")})
	if len(facts) != 0 || run.Status != "SKIPPED" || run.Note == "" {
		t.Fatalf("without a model: %+v %+v", facts, run)
	}
}

func TestOwnerNameGrowsTheSearchNameFromASelfStatedCaption(t *testing.T) {
	f := func(kind, value, relation, source string) domain.CaptionFact {
		return domain.CaptionFact{Kind: kind, Value: value, Relation: relation, Source: source}
	}
	facts := []domain.CaptionFact{
		f(domain.CaptionPerson, "Haikal Satrio Dewandaru", "identity", domain.CaptionFromModel),
		f(domain.CaptionPerson, "Haikal Satrio Dewandaru", "identity", domain.CaptionFromModel),
		f(domain.CaptionPerson, "Dina Putri", "best friend", domain.CaptionFromModel),
		f(domain.CaptionPerson, "@dina.putri", "", domain.CaptionFromTag),
		f(domain.CaptionPerson, "Haikal", "identity", domain.CaptionFromModel),
	}
	if got := OwnerName(facts, "haikal"); got != "Haikal Satrio Dewandaru" {
		t.Fatalf("owner name not promoted: %q", got)
	}
	// A name that merely repeats the subject adds nothing.
	if got := OwnerName(facts, "Haikal Satrio Dewandaru"); got != "" {
		t.Fatalf("a name equal to the subject must not be promoted: %q", got)
	}
	// A person close to the owner, or a tag, is never the owner's own name.
	if got := OwnerName([]domain.CaptionFact{f(domain.CaptionPerson, "Dina Putri", "best friend", domain.CaptionFromModel)}, "haikal"); got != "" {
		t.Fatalf("a friend must not be promoted: %q", got)
	}
	if got := OwnerName(nil, "haikal"); got != "" {
		t.Fatalf("no facts means no owner name: %q", got)
	}
}

func TestSelfStatedNameReadsTheOwnerFromTheCaptionText(t *testing.T) {
	posts := []Post{
		{Caption: "I'm Haikal Satrio Dewandaru and this is my graduation 🎓"},
		{Caption: "nama saya Haikal, senang kenalan"},
		{Caption: "I'm so happy today"},
		{Caption: "Senang bisa ikut TECHCOMFEST 2026"},
	}
	if got := SelfStatedName(posts, "haikal"); got != "Haikal Satrio Dewandaru" {
		t.Fatalf("self-stated name not read: %q", got)
	}
	f, ok := SelfStatedFact(posts, "haikal")
	if !ok || f.Source != domain.CaptionFromSelfStated || f.Kind != domain.CaptionPerson || f.Relation != "identity" || !strings.Contains(f.Quote, "I'm Haikal Satrio Dewandaru") {
		t.Fatalf("self-stated name not kept as a quoted fact: %+v %v", f, ok)
	}
	// A phrase that is not a capitalized name yields nothing.
	if got := SelfStatedName([]Post{{Caption: "I'm so happy today"}}, "haikal"); got != "" {
		t.Fatalf("lowercase self phrase misread as a name: %q", got)
	}
	// A name that does not extend the subject is not the owner.
	if got := SelfStatedName([]Post{{Caption: "I'm Dina Putri and this is my brother"}}, "haikal"); got != "" {
		t.Fatalf("a different name must not be read as the owner: %q", got)
	}
	// Sentence punctuation after the name is not part of it.
	if got := SelfStatedName([]Post{{Caption: "I'm Haikal Satrio. See you there!"}}, "haikal"); got != "Haikal Satrio" {
		t.Fatalf("sentence punctuation kept in the name: %q", got)
	}
}
