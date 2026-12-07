package collector

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// socialTransport lets a test answer the public API call without a network.
type socialTransport func(*http.Request) (*http.Response, error)

func (f socialTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func socialResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{Request: req, StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func socialContext(t *testing.T, budget int) context.Context {
	t.Helper()
	return WithAccess(context.Background(), &AccessOptions{StateDir: t.TempDir(), MaxRetries: 1}, budget)
}

// postValue decodes a {platform}_post fact back to the common post shape.
func postValue(t *testing.T, fact Fact) struct {
	URL         string   `json:"url"`
	PublishedAt string   `json:"published_at"`
	Caption     *string  `json:"caption"`
	Location    string   `json:"location"`
	TaggedUsers []string `json:"tagged_users"`
} {
	t.Helper()
	var post struct {
		URL         string   `json:"url"`
		PublishedAt string   `json:"published_at"`
		Caption     *string  `json:"caption"`
		Location    string   `json:"location"`
		TaggedUsers []string `json:"tagged_users"`
	}
	if err := json.Unmarshal([]byte(fact.Value), &post); err != nil {
		t.Fatalf("post %s is not the shared post shape: %v", fact.Type, err)
	}
	return post
}

func factsOfType(p Profile, typ string) []Fact {
	var out []Fact
	for _, f := range p.Facts {
		if f.Type == typ {
			out = append(out, f)
		}
	}
	return out
}

func TestBlueskyPostsComeFromPublicAPI(t *testing.T) {
	calls := 0
	s := NewSocial(time.Second)
	s.client.Transport = socialTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "public.api.bsky.app" || req.URL.Path != "/xrpc/app.bsky.feed.getAuthorFeed" {
			t.Fatalf("unexpected request: %s", req.URL)
		}
		if req.URL.Query().Get("actor") != "mira.bsky.social" || req.URL.Query().Get("limit") != "50" {
			t.Fatalf("unexpected query: %s", req.URL.RawQuery)
		}
		return socialResponse(req, 200, `{"feed":[{"post":{"uri":"at://did:plc:abc/app.bsky.feed.post/3k2one","indexedAt":"2026-11-20T10:00:00Z","author":{"handle":"mira.bsky.social"},"record":{"text":"Kopi pagi di Senayan dengan @dina.bsky.social #kuliner","createdAt":"2026-11-20T09:30:00Z"}}},{"post":{"uri":"at://did:plc:abc/app.bsky.feed.post/3k2two","author":{"handle":"mira.bsky.social"},"record":{"text":"Besok mulai kerja di PT Contoh!","createdAt":"2026-11-21T08:00:00Z"}}}]}`), nil
	})
	r := s.Collect(socialContext(t, 2), Query{URL: "https://bsky.app/profile/mira.bsky.social", Budget: 2, SocialPosts: 50})
	if r.Status != "SUCCESS" || r.Requests != 1 || calls != 1 || len(r.Profiles) != 1 {
		t.Fatalf("%+v calls=%d", r, calls)
	}
	p := r.Profiles[0]
	posts := factsOfType(p, "bluesky_post")
	if len(posts) != 2 {
		t.Fatalf("bluesky posts = %d, facts %+v", len(posts), p.Facts)
	}
	first := postValue(t, posts[0])
	if first.URL != "https://bsky.app/profile/mira.bsky.social/post/3k2one" || first.PublishedAt != "2026-11-20T09:30:00Z" || first.Caption == nil || *first.Caption != "Kopi pagi di Senayan dengan @dina.bsky.social #kuliner" {
		t.Fatalf("first bluesky post: %+v", first)
	}
	if source, ok := p.FactSources["bluesky_post\x00"+posts[0].Value]; !ok || source.URL != first.URL || source.Rule != "bluesky-post-v1" || source.ResponseSHA256 == "" || source.RequestURL == "" {
		t.Fatalf("bluesky post provenance: %+v", source)
	}
	if len(factsOfType(p, "bluesky_collection")) != 1 {
		t.Fatalf("expected one bluesky_collection, facts %+v", p.Facts)
	}
}

func TestRedditPostsIncludeSubredditAsLocation(t *testing.T) {
	s := NewSocial(time.Second)
	s.client.Transport = socialTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "www.reddit.com" || req.URL.Path != "/user/mira/submitted.json" {
			t.Fatalf("unexpected request: %s", req.URL)
		}
		return socialResponse(req, 200, `{"data":{"children":[{"data":{"title":"First day at the new job","selftext":"Nervous but excited.","permalink":"/r/cscareerquestions/comments/abc/first_day/","created_utc":1763740800,"subreddit":"cscareerquestions"}}]}}`), nil
	})
	r := s.Collect(socialContext(t, 1), Query{URL: "https://www.reddit.com/user/mira", Budget: 1})
	if r.Status != "SUCCESS" || len(r.Profiles) != 1 {
		t.Fatalf("%+v", r)
	}
	posts := factsOfType(r.Profiles[0], "reddit_post")
	if len(posts) != 1 {
		t.Fatalf("reddit posts = %d", len(posts))
	}
	post := postValue(t, posts[0])
	if post.URL != "https://www.reddit.com/r/cscareerquestions/comments/abc/first_day/" || post.Location != "r/cscareerquestions" || post.PublishedAt != "2025-11-21T16:00:00Z" {
		t.Fatalf("reddit post: %+v", post)
	}
	if post.Caption == nil || *post.Caption != "First day at the new job\n\nNervous but excited." {
		t.Fatalf("reddit caption: %+v", post.Caption)
	}
}

func TestDevPostsCarryTagsAndPublicationTime(t *testing.T) {
	s := NewSocial(time.Second)
	s.client.Transport = socialTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "dev.to" || req.URL.Path != "/api/articles" || req.URL.Query().Get("username") != "mira" {
			t.Fatalf("unexpected request: %s", req.URL)
		}
		return socialResponse(req, 200, `[{"title":"Securing a local LLM","description":"Notes from my internship project.","url":"https://dev.to/mira/securing-a-local-llm","published_at":"2026-10-02T00:00:00Z","tag_list":["security","llm"]}]`), nil
	})
	r := s.Collect(socialContext(t, 1), Query{URL: "https://dev.to/mira", Budget: 1})
	if r.Status != "SUCCESS" || len(r.Profiles) != 1 {
		t.Fatalf("%+v", r)
	}
	posts := factsOfType(r.Profiles[0], "devto_post")
	if len(posts) != 1 {
		t.Fatalf("devto posts = %d", len(posts))
	}
	post := postValue(t, posts[0])
	if post.URL != "https://dev.to/mira/securing-a-local-llm" || post.PublishedAt != "2026-10-02T00:00:00Z" || len(post.TaggedUsers) != 2 || post.TaggedUsers[0] != "#security" {
		t.Fatalf("devto post: %+v", post)
	}
}

func TestPlatformsWithoutPublicAPIReportBlocked(t *testing.T) {
	for _, platform := range []string{"threads", "x", "facebook"} {
		s := NewSocial(time.Second)
		calls := 0
		s.client.Transport = socialTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			return nil, io.ErrUnexpectedEOF
		})
		var raw string
		switch platform {
		case "threads":
			raw = "https://www.threads.com/@mira"
		case "x":
			raw = "https://x.com/mira"
		case "facebook":
			raw = "https://www.facebook.com/mira"
		}
		r := s.Collect(socialContext(t, 1), Query{URL: raw, Budget: 1, SocialPosts: 50})
		if r.Status != "BLOCKED" || calls != 0 || !strings.Contains(r.Events[0].Detail, "no login-free public post API") {
			t.Fatalf("%s: %+v calls=%d", platform, r, calls)
		}
	}
}

func TestSocialCollectRequiresAKnownProfile(t *testing.T) {
	s := NewSocial(time.Second)
	r := s.Collect(socialContext(t, 1), Query{URL: "https://example.org/not-a-profile", Budget: 1})
	if r.Status != "BLOCKED" || r.Events[0].Operation != "social:input" {
		t.Fatalf("%+v", r)
	}
	r = s.Collect(socialContext(t, 1), Query{URL: "https://bsky.app/profile/mira", Budget: 0})
	if r.Status != "BLOCKED" {
		t.Fatalf("zero budget: %+v", r)
	}
}

func TestPublicPageRoutesSocialPlatformsToTheSocialCollector(t *testing.T) {
	page := NewPublicPage(time.Second, nil).(*publicPage)
	if _, ok := page.social.(*Social); !ok {
		t.Fatalf("public page has no social collector: %T", page.social)
	}
	for platform, want := range map[string]bool{"bluesky": true, "reddit": true, "devto": true, "threads": true, "x": true, "facebook": true, "instagram": false, "linkedin": false} {
		if got := socialPlatform(platform); got != want {
			t.Fatalf("socialPlatform(%s) = %t, want %t", platform, got, want)
		}
	}
}

// The public API response is untrusted data: a record that is not a post, a
// missing URL or an unknown shape is skipped instead of becoming a post.
func TestMalformedSocialPostsAreSkipped(t *testing.T) {
	s := NewSocial(time.Second)
	s.client.Transport = socialTransport(func(req *http.Request) (*http.Response, error) {
		return socialResponse(req, 200, `{"data":{"children":[{"kind":"t3","data":{"title":""}},{"kind":"t3","data":{"title":"Has a link","permalink":"/r/test/comments/x/y/","created_utc":1763740800}}]}}`), nil
	})
	r := s.Collect(socialContext(t, 1), Query{URL: "https://www.reddit.com/user/mira", Budget: 1})
	posts := factsOfType(r.Profiles[0], "reddit_post")
	if r.Status != "SUCCESS" || len(posts) != 1 {
		t.Fatalf("%+v posts=%d", r, len(posts))
	}
	if post := postValue(t, posts[0]); post.URL != "https://www.reddit.com/r/test/comments/x/y/" {
		t.Fatalf("kept post: %+v", post)
	}
}
