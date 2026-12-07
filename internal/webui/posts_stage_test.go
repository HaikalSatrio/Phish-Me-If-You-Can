package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	ig "github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/instagram"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scenario"
)

// localModel answers like Ollama's chat endpoint, proposing a detail for
// every caption that names one of the given phrases.
func localModel(t *testing.T, phrases map[string][2]string) scenario.Config {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		var in struct {
			Posts []struct{ ID, Caption string } `json:"posts"`
		}
		json.Unmarshal([]byte(req.Messages[1].Content), &in)
		items := []map[string]any{}
		for _, p := range in.Posts {
			for phrase, kind := range phrases {
				if strings.Contains(p.Caption, phrase) {
					items = append(items, map[string]any{"post": p.ID, "kind": kind[0], "value": phrase, "relation": kind[1], "quote": p.Caption, "useful": true, "use": "A scammer could mention it."})
				}
			}
		}
		content, _ := json.Marshal(map[string]any{"items": items})
		json.NewEncoder(w).Encode(map[string]any{"done": true, "message": map[string]any{"content": string(content)}})
	}))
	t.Cleanup(s.Close)
	return scenario.Config{URL: s.URL, Model: "fake:1b", TimeoutSeconds: 5}
}

// A Deep Search from a confirmed Instagram profile reads its posts at
// length, keeps what they reveal, and searches the web for the name next to
// the places and events the posts name.
func TestDeepSearchReadsPostsAndSearchesWhatTheyReveal(t *testing.T) {
	s := newTestServer(t)
	s.options.Narrator = localModel(t, map[string][2]string{"TECHCOMFEST 2026": {"event", "took part"}, "Dina": {"person", "best friend"}})
	parent, err := s.read("demo")
	if err != nil {
		t.Fatal(err)
	}
	parent.Search.Scope = "Public web observations only."
	seed := -1
	for i, cand := range parent.Candidates {
		if cand.ID == "demo-instagram" {
			seed = i
		}
	}
	parent.Candidates[seed].Decision = "CONFIRM"
	igURL := parent.Candidates[seed].ProfileURL
	parentID := "0123456789abcdef01234568"
	if err := s.save(parentID, parent, Audit{Action: "import"}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var queries []collector.Query
	s.options.Factory = func() (collector.Collector, error) {
		return collectorFunc(func(_ context.Context, q collector.Query) collector.Result {
			mu.Lock()
			queries = append(queries, q)
			mu.Unlock()
			if q.InstagramPosts == 0 {
				return collector.Result{Status: "EMPTY", Requests: 2}
			}
			user := "pmiyc_demo_mira_7421"
			caption := func(text string) *string { return &text }
			posts := []ig.Post{
				{URL: "https://www.instagram.com/p/AAA/", PublishedAt: "2026-11-20T10:00:00Z", Caption: caption("I'm Mira Example Putri. Juara 2 di TECHCOMFEST 2026! Makasih semua"), Location: "Universitas Contoh"},
				{URL: "https://www.instagram.com/p/BBB/", PublishedAt: "2026-11-10T10:00:00Z", Caption: caption("Ngopi sore bareng Dina di kafe favorit"), TaggedUsers: []string{"dina.example"}},
			}
			p := collector.Profile{Key: "demo-instagram", Platform: "instagram", URL: igURL, SourceURL: igURL, Login: user, Name: "Mira Example", FactSources: map[string]collector.FactSource{}}
			for _, post := range posts {
				post.PublisherUsername, post.PublisherID, post.PublisherIDType, post.SourceKind, post.ClaimStatus, post.TimestampStatus = user, "424242", "user_id", "timeline", "UNVERIFIED", "KNOWN"
				post.Mentions, post.Hashtags = []string{}, []string{}
				value, _ := json.Marshal(post)
				p.Facts = append(p.Facts, collector.Fact{Type: "instagram_post", Value: string(value)})
				p.FactSources["instagram_post\x00"+string(value)] = collector.FactSource{URL: post.URL, RequestURL: "https://www.instagram.com/api/graphql", ResponseSHA256: strings.Repeat("a", 64), ObservedAt: "2026-12-01T00:00:00Z", Rule: "instagram-timeline-v1"}
			}
			meta, _ := json.Marshal(ig.Report{Username: user, Profile: &ig.Profile{UserID: "424242", Username: user}, NextCursor: "older-posts", Posts: []ig.Post{}})
			p.Facts = append(p.Facts, collector.Fact{Type: "instagram_collection", Value: string(meta)})
			return collector.Result{Status: "SUCCESS", Requests: 4, Events: []collector.Event{{Operation: "instagram:posts", Status: "SUCCESS"}}, Profiles: []collector.Profile{p}}
		}), nil
	}
	w := request(s, "POST", "/api/cases/"+parentID+"/deepen", deepenRequest{CandidateID: "demo-instagram", Authorized: true, Authorization: "own-account"}, true)
	var job Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for job.Status != "complete" && job.Status != "error" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		json.Unmarshal(request(s, "GET", "/api/jobs/"+job.ID, nil, false).Body.Bytes(), &job)
	}
	if job.Status != "complete" || job.Note != "" {
		t.Fatalf("job: %+v", job)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 2 {
		t.Fatalf("expected the Deep Search and one follow-up, got %d queries", len(queries))
	}
	first, follow := queries[0], queries[1]
	if first.InstagramPosts != collector.DefaultDeepPosts || first.InstagramAfter == nil {
		t.Fatalf("the confirmed profile did not get a long read: %+v", first)
	}
	if follow.InstagramPosts != 0 || len(follow.URLs) != 0 || follow.Name != "Mira Example Putri" || !sameSet(follow.Names, "Mira Example") || !sameSet(follow.Topics, "TECHCOMFEST 2026", "Universitas Contoh", "Dina") {
		t.Fatalf("follow-up search: name %q names %v topics %v urls %v posts %d", follow.Name, follow.Names, follow.Topics, follow.URLs, follow.InstagramPosts)
	}

	result, err := s.read(job.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Target.Name != "Mira Example Putri" {
		t.Fatalf("the fuller name the posts state was not adopted: %q", result.Target.Name)
	}
	// The last stage of the job is curating what the collected pages reveal;
	// the follow-up search itself already used the fuller name, asserted above.
	if !strings.Contains(job.Stage, "curating") {
		t.Fatalf("the final stage is not curation: %q", job.Stage)
	}
	kinds := map[string]string{}
	for _, f := range result.CaptionFacts {
		kinds[f.Kind+":"+f.Value] = f.Source
	}
	for want, source := range map[string]string{"event:TECHCOMFEST 2026": domain.CaptionFromModel, "person:Dina": domain.CaptionFromModel, "place:Universitas Contoh": domain.CaptionFromLocationTag, "person:@dina.example": domain.CaptionFromTag} {
		if kinds[want] != source {
			t.Errorf("caption fact %s from %q, have %v", want, source, kinds)
		}
	}
	if len(result.CaptionReads) != 2 || result.CaptionReads[0].Read != 2 || result.CaptionReads[0].Status != "SUCCESS" || result.CaptionReads[1].Source != "pages" {
		t.Fatalf("caption reading: %+v", result.CaptionReads)
	}

	// The next Deep Search continues with older posts and reads only those.
	if got := instagramSeeds(result, []string{"demo-instagram"}); got["pmiyc_demo_mira_7421"] != "older-posts" {
		t.Fatalf("resume cursor: %v", got)
	}

	// The event counts toward the score, from the subject's own post.
	var view View
	if err := json.Unmarshal(request(s, "GET", "/api/cases/"+job.CaseID, nil, false).Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	counted := false
	for _, f := range view.Report.DerivedFacts {
		counted = counted || f.Value == "TECHCOMFEST 2026" && f.Category == "public_event"
	}
	named := false
	if view.Posts != nil {
		for _, g := range view.Posts.Groups {
			if g.Title != "Your own name in your posts" {
				continue
			}
			for _, it := range g.Items {
				named = named || it.Value == "Mira Example Putri"
			}
		}
	}
	if !counted || view.Posts == nil || len(view.Posts.Groups) == 0 || !named {
		t.Fatalf("caption facts missing from the score, the view, or the name group: derived %+v posts %+v", view.Report.DerivedFacts, view.Posts)
	}
}

func sameSet(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, v := range got {
		seen[v] = true
	}
	for _, v := range want {
		if !seen[v] {
			return false
		}
	}
	return true
}
