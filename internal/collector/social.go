package collector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Social collects public posts from social platforms that expose a public API
// without login: Bluesky, Reddit and DEV. Threads, X and Facebook have no
// login-free public post API, so they report an honest BLOCKED rather than
// scraping behind a login wall or solving a CAPTCHA. Each post is emitted as
// a {platform}_post fact with the same JSON shape as an Instagram post, so the
// caption reader and the curation pass read it the same way.
type Social struct {
	client *http.Client
}

func NewSocial(timeout time.Duration) *Social {
	if timeout <= 0 || timeout > 20*time.Second {
		timeout = 20 * time.Second
	}
	return &Social{client: publicClient(timeout)}
}

// socialPostLimit bounds one long read of a social profile when the caller does
// not ask for a specific count.
const socialPostLimit = 100

func (s *Social) Collect(ctx context.Context, q Query) Result {
	r := Result{Status: "BLOCKED", Incomplete: true}
	limit := socialPostLimit
	if q.SocialPosts > 0 {
		limit = q.SocialPosts
	}
	if q.Budget < 1 || limit < 1 {
		r.Events = []Event{{"social:input", "BLOCKED", "A profile URL and a positive budget are required"}}
		return r
	}
	platform, handle, ok := AccountRoute(q.URL)
	if !ok {
		r.Events = []Event{{"social:input", "BLOCKED", "A public social profile URL is required"}}
		return r
	}
	switch platform {
	case "bluesky":
		return s.bluesky(ctx, handle, limit)
	case "reddit":
		return s.reddit(ctx, handle, limit)
	case "devto":
		return s.devto(ctx, handle, limit)
	case "threads", "x", "facebook":
		r.Events = []Event{{"social:" + platform, "BLOCKED", platform + " has no login-free public post API; no login or CAPTCHA bypass attempted"}}
		return r
	default:
		r.Events = []Event{{"social:input", "BLOCKED", "Unsupported social platform: " + platform}}
		return r
	}
}

// socialPostJSON is the common shape every platform's posts are normalized to,
// matching an Instagram post so captions.Posts reads them unchanged.
type socialPostJSON struct {
	URL         string   `json:"url"`
	PublishedAt string   `json:"published_at"`
	Caption     *string  `json:"caption"`
	Location    string   `json:"location,omitempty"`
	TaggedUsers []string `json:"tagged_users,omitempty"`
}

// socialResult builds the profile and post facts from the normalized posts.
func socialResult(platform, handle, profileURL, requestURL, sha256 string, posts []socialPostJSON) Result {
	r := Result{Status: "SUCCESS", Requests: 1}
	observed := time.Now().UTC().Format(time.RFC3339)
	source := FactSource{URL: profileURL, RequestURL: requestURL, ObservedAt: observed, ResponseSHA256: sha256, Rule: platform + "-profile-v1"}
	result := Profile{Key: keyFor("web", profileURL), Platform: platform, URL: profileURL, SourceURL: profileURL, Login: handle, FactSources: map[string]FactSource{"username": source}}
	add := func(kind, value string, proof FactSource) {
		result.Facts = append(result.Facts, Fact{Type: kind, Value: value})
		result.FactSources[kind+"\x00"+value] = proof
	}
	add("page_title", platformLabel(platform, handle), source)
	for _, p := range posts {
		value, _ := json.Marshal(p)
		add(platform+"_post", string(value), FactSource{URL: p.URL, RequestURL: requestURL, ObservedAt: observed, ResponseSHA256: sha256, Rule: platform + "-post-v1"})
	}
	meta, _ := json.Marshal(map[string]any{"platform": platform, "handle": handle, "collected": len(posts), "source": "public-api"})
	add(platform+"_collection", string(meta), source)
	r.Profiles = []Profile{result}
	r.Events = []Event{{"social:" + platform, "SUCCESS", fmt.Sprintf("Public API collected %d posts from @%s", len(posts), handle)}}
	return r
}

func platformLabel(platform, handle string) string {
	switch platform {
	case "bluesky":
		return "@" + handle + " | Bluesky"
	case "reddit":
		return "u/" + handle + " | Reddit"
	case "devto":
		return handle + " | DEV"
	}
	return handle + " | " + platform
}

func socialBlocked(platform, detail string) Result {
	return Result{Status: "BLOCKED", Incomplete: true, Events: []Event{{"social:" + platform, "BLOCKED", detail}}}
}

func hashBody(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// --- Bluesky ---

func (s *Social) bluesky(ctx context.Context, handle string, limit int) Result {
	limit = min(limit, 100)
	api := fmt.Sprintf("https://public.api.bsky.app/xrpc/app.bsky.feed.getAuthorFeed?actor=%s&limit=%d", handle, limit)
	body, status, detail, _ := readPublic(ctx, s.client, api, map[string]string{"Accept": "application/json"})
	if status != "SUCCESS" {
		return socialBlocked("bluesky", "Bluesky public API: "+detail)
	}
	var resp struct {
		Feed []struct {
			Post struct {
				URI       string `json:"uri"`
				IndexedAt string `json:"indexedAt"`
				Author    struct {
					Handle string `json:"handle"`
				} `json:"author"`
				Record struct {
					Text      string `json:"text"`
					CreatedAt string `json:"createdAt"`
				} `json:"record"`
			} `json:"post"`
		} `json:"feed"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return socialBlocked("bluesky", "Bluesky API returned invalid JSON")
	}
	var posts []socialPostJSON
	for _, item := range resp.Feed {
		rkey := rkeyFromURI(item.Post.URI)
		if rkey == "" {
			continue
		}
		author := item.Post.Author.Handle
		if author == "" {
			author = handle
		}
		published := item.Post.Record.CreatedAt
		if published == "" {
			published = item.Post.IndexedAt
		}
		caption := item.Post.Record.Text
		posts = append(posts, socialPostJSON{URL: fmt.Sprintf("https://bsky.app/profile/%s/post/%s", author, rkey), PublishedAt: published, Caption: &caption})
		if len(posts) >= limit {
			break
		}
	}
	return socialResult("bluesky", handle, "https://bsky.app/profile/"+handle, api, hashBody(body), posts)
}

// rkeyFromURI extracts the record key from an at:// URI:
// at://did:plc:abc/app.bsky.feed.post/3k2xyz.
func rkeyFromURI(uri string) string {
	parts := strings.Split(uri, "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[len(parts)-1]
}

// --- Reddit ---

func (s *Social) reddit(ctx context.Context, handle string, limit int) Result {
	limit = min(limit, 100)
	api := fmt.Sprintf("https://www.reddit.com/user/%s/submitted.json?limit=%d&raw_json=1", handle, limit)
	body, status, detail, _ := readPublic(ctx, s.client, api, map[string]string{"Accept": "application/json", "User-Agent": "PMIYC/0.3 public-exposure-research"})
	if status != "SUCCESS" {
		return socialBlocked("reddit", "Reddit public API: "+detail)
	}
	var resp struct {
		Data struct {
			Children []struct {
				Data struct {
					Title     string  `json:"title"`
					Selftext  string  `json:"selftext"`
					Permalink string  `json:"permalink"`
					Created   float64 `json:"created_utc"`
					Subreddit string  `json:"subreddit"`
				} `json:"data"`
			} `json:"children"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return socialBlocked("reddit", "Reddit API returned invalid JSON")
	}
	var posts []socialPostJSON
	for _, item := range resp.Data.Children {
		if item.Data.Permalink == "" {
			continue
		}
		published := ""
		if item.Data.Created > 0 {
			published = time.Unix(int64(item.Data.Created), 0).UTC().Format(time.RFC3339)
		}
		caption := item.Data.Title
		if item.Data.Selftext != "" {
			caption = item.Data.Title + "\n\n" + item.Data.Selftext
		}
		location := ""
		if item.Data.Subreddit != "" {
			location = "r/" + item.Data.Subreddit
		}
		posts = append(posts, socialPostJSON{URL: "https://www.reddit.com" + item.Data.Permalink, PublishedAt: published, Caption: &caption, Location: location})
		if len(posts) >= limit {
			break
		}
	}
	return socialResult("reddit", handle, "https://www.reddit.com/user/"+handle, api, hashBody(body), posts)
}

// --- DEV ---

func (s *Social) devto(ctx context.Context, handle string, limit int) Result {
	limit = min(limit, 1000)
	api := fmt.Sprintf("https://dev.to/api/articles?username=%s&per_page=%d", handle, limit)
	body, status, detail, _ := readPublic(ctx, s.client, api, map[string]string{"Accept": "application/json"})
	if status != "SUCCESS" {
		return socialBlocked("devto", "DEV public API: "+detail)
	}
	var resp []struct {
		Title       string   `json:"title"`
		Description string   `json:"description"`
		URL         string   `json:"url"`
		PublishedAt string   `json:"published_at"`
		TagList     []string `json:"tag_list"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return socialBlocked("devto", "DEV API returned invalid JSON")
	}
	var posts []socialPostJSON
	for _, item := range resp {
		if item.URL == "" {
			continue
		}
		caption := item.Title
		if item.Description != "" {
			caption = item.Title + "\n\n" + item.Description
		}
		var tagged []string
		for _, tag := range item.TagList {
			tagged = append(tagged, "#"+tag)
		}
		posts = append(posts, socialPostJSON{URL: item.URL, PublishedAt: item.PublishedAt, Caption: &caption, TaggedUsers: tagged})
		if len(posts) >= limit {
			break
		}
	}
	return socialResult("devto", handle, "https://dev.to/"+handle, api, hashBody(body), posts)
}
