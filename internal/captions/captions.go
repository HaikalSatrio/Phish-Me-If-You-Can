// Package captions reads the account owner's own Instagram posts for the
// details of their life a scammer could use: places they went, people close
// to them, events, groups, schools, workplaces, hobbies and plans.
//
// Places and tagged accounts come straight from Instagram's own fields. The
// captions are read by a local model, and every detail it proposes must be
// copied from the caption with the words around it, or it is dropped.
package captions

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/clues"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/curation"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/instagram"
)

// Post is one of the account's own posts as the reader sees it.
type Post struct {
	EvidenceID  string
	CandidateID string
	URL         string
	PublishedAt string
	Caption     string
	Location    string
	Tagged      []string
	// EvidenceType is the evidence type the post was read from, such as
	// "instagram_post". It is "instagram_post" for posts read from Instagram
	// and the platform's post type for posts read from other social platforms.
	EvidenceType string
}

// postTypes are the evidence types that hold one social post as JSON with a
// url, published_at, caption, location and tagged_users. Instagram posts are
// the original shape; the other platforms' collectors write the same fields.
var postTypes = map[string]bool{
	"instagram_post": true,
	"bluesky_post":   true,
	"reddit_post":    true,
	"devto_post":     true,
	"threads_post":   true,
	"x_post":         true,
	"facebook_post":  true,
}

// Posts returns a candidate's collected posts, newest first, each once even
// when several reads collected it; the latest read of a post wins.
func Posts(c domain.Case, candidateID string) []Post {
	byURL := map[string]int{}
	var out []Post
	for _, e := range c.Evidence {
		if e.CandidateID != candidateID || !postTypes[e.Type] || e.Status != "OBSERVED" || e.SupersededBy != "" {
			continue
		}
		var raw struct {
			URL         string   `json:"url"`
			PublishedAt string   `json:"published_at"`
			Caption     *string  `json:"caption"`
			Location    string   `json:"location"`
			Tagged      []string `json:"tagged_users"`
		}
		if json.Unmarshal([]byte(e.Value), &raw) != nil || raw.URL == "" {
			continue
		}
		p := Post{EvidenceID: e.ID, CandidateID: candidateID, URL: raw.URL, PublishedAt: raw.PublishedAt, Location: raw.Location, Tagged: raw.Tagged, EvidenceType: e.Type}
		if p.PublishedAt == "" {
			// An older timeline read did not state the time; the shortcode in
			// the permalink still carries it.
			if at, ok := instagram.PublishedAtFromURL(raw.URL); ok {
				p.PublishedAt = at
			}
		}
		if raw.Caption != nil {
			p.Caption = *raw.Caption
		}
		if i, ok := byURL[p.URL]; ok {
			out[i] = p
			continue
		}
		byURL[p.URL] = len(out)
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt > out[j].PublishedAt })
	return out
}

// FromTags reads the places Instagram attached to the posts and the accounts
// tagged in their photos. A place the owner tagged is somewhere they went. A
// person tagged in two or more posts is someone close enough to be
// impersonated; one tag alone may be a stranger in a group photo.
func FromTags(posts []Post) []domain.CaptionFact {
	tagged := map[string]int{}
	for _, p := range posts {
		for _, u := range p.Tagged {
			tagged[u]++
		}
	}
	var out []domain.CaptionFact
	for _, p := range posts {
		if p.Location != "" {
			out = append(out, fact(p, domain.CaptionPlace, p.Location, "tagged as the post's location", p.Location, true, "A scammer can mention a trip, a booking or an event at this place.", domain.CaptionFromLocationTag))
		}
		for _, u := range p.Tagged {
			useful := tagged[u] >= 2
			use := ""
			if useful {
				use = fmt.Sprintf("Tagged in %d posts: a scammer can pretend to be this person or claim to know them.", tagged[u])
			}
			out = append(out, fact(p, domain.CaptionPerson, "@"+u, "tagged in the photo", "@"+u, useful, use, domain.CaptionFromTag))
		}
	}
	return out
}

func fact(p Post, kind, value, relation, quote string, useful bool, use, source string) domain.CaptionFact {
	f := domain.CaptionFact{CandidateID: p.CandidateID, EvidenceID: p.EvidenceID, EvidenceType: p.EvidenceType, PostURL: p.URL, PublishedAt: p.PublishedAt, Kind: kind, Value: clip(value, 200), Relation: clip(relation, 120), Quote: clip(quote, 500), Useful: useful, Use: clip(use, 300), Source: source}
	f.ID = factID(f)
	return f
}

// factID is stable for the same detail of the same source, so a later read of
// the post or page does not add it twice. An empty type is an Instagram post,
// which is how older facts were recorded.
func factID(f domain.CaptionFact) string {
	typ := f.EvidenceType
	if typ == "" {
		typ = "instagram_post"
	}
	sum := sha256.Sum256([]byte(f.CandidateID + "\x00" + f.PostURL + "\x00" + typ + "\x00" + f.Kind + "\x00" + clues.Fold(f.Value)))
	return fmt.Sprintf("cap-%x", sum[:8])
}

// Merge adds new facts to the existing ones, keeping the existing fact when
// the same detail of the same post is read again.
func Merge(existing, add []domain.CaptionFact) []domain.CaptionFact {
	out := append([]domain.CaptionFact(nil), existing...)
	seen := map[string]bool{}
	for _, f := range out {
		seen[f.ID] = true
	}
	for _, f := range add {
		if !seen[f.ID] {
			seen[f.ID] = true
			out = append(out, f)
		}
	}
	return out
}

// topicKinds are the kinds worth searching the web for next to the name:
// they name a place, an event, a group or a plan that pages about the person
// may mention. A person becomes a topic only with an explicit relation, so a
// tagged stranger in a group photo does not drag the search away from the
// subject; a boss or a close friend does, because pages that mention both are
// the strongest material for a pretext.
var topicKinds = map[string]bool{
	domain.CaptionPlace: true, domain.CaptionEvent: true, domain.CaptionOrganization: true,
	domain.CaptionSchool: true, domain.CaptionWorkplace: true, domain.CaptionPlan: true,
}

// topicPerson reports whether a person fact names someone close enough to be
// worth searching next to the subject.
func topicPerson(f domain.CaptionFact) bool {
	return f.Useful && f.Relation != "" && !domain.SelfRelation(f.Relation) && strings.TrimSpace(f.Value) != ""
}

// Topics returns up to max useful details to search for next to the name,
// the ones seen in the most sources first.
func Topics(facts []domain.CaptionFact, max int) []string {
	type topic struct {
		value string
		posts map[string]bool
	}
	byValue := map[string]*topic{}
	var order []string
	for _, raw := range facts {
		if !raw.Useful {
			continue
		}
		for _, f := range curation.Facts(raw) {
			if !curation.Curated(f) || utf8.RuneCountInString(f.Value) < 3 || utf8.RuneCountInString(f.Value) > 100 {
				continue
			}
			if f.Kind == domain.CaptionPerson {
				if !topicPerson(f) {
					continue
				}
			} else if !topicKinds[f.Kind] {
				continue
			}
			key := clues.Fold(f.Value)
			t, ok := byValue[key]
			if !ok {
				t = &topic{value: strings.TrimSpace(f.Value), posts: map[string]bool{}}
				byValue[key] = t
				order = append(order, key)
			}
			t.posts[f.PostURL] = true
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return len(byValue[order[i]].posts) > len(byValue[order[j]].posts) })
	var out []string
	for _, key := range order {
		if len(out) == max {
			break
		}
		out = append(out, byValue[key].value)
	}
	return out
}

// OwnerName returns the fullest name the owner states for themselves in their
// own posts: a person fact the caption model read whose relation marks it as
// the owner ("I'm Haikal Satrio Dewandaru"). It must extend the subject rather
// than merely repeat it, so a single first name in the search can grow into a
// legal name for the next search. It is empty when no post states one.
func OwnerName(facts []domain.CaptionFact, subject string) string {
	if strings.Join(strings.Fields(subject), " ") == "" {
		return ""
	}
	best := ""
	for _, f := range facts {
		if f.Kind != domain.CaptionPerson || (f.Source != domain.CaptionFromModel && f.Source != domain.CaptionFromSelfStated) || !domain.SelfRelation(f.Relation) {
			continue
		}
		value := strings.TrimSpace(f.Value)
		if !ExtendsName(value, subject) {
			continue
		}
		if len(strings.Fields(value)) > len(strings.Fields(best)) {
			best = value
		}
	}
	return best
}

// selfIntro matches a caption that states the owner's own name, in English or
// Indonesian: "I'm Haikal Satrio Dewandaru", "nama saya Haikal Satrio", "my
// name is Haikal Satrio". The captured name must be capitalized, so phrases
// such as "I'm so happy" are ignored.
var selfIntro = regexp.MustCompile(`(?i:\b(?:i'm|i am|my name is|nama saya|namaku|nama lengkap saya|saya adalah|saya bernama|aku adalah|aku bernama))\s+([A-Z][A-Za-z'-]*(?:\s+[A-Z][A-Za-z'-]*){1,5})`)

// SelfStatedFact scans the posts' captions for a self-introduction that names
// the owner and returns the fullest name that extends the subject, as a fact
// quoted from the caption. It is deterministic, unlike the caption model's
// person facts, which may or may not label the owner themself.
func SelfStatedFact(posts []Post, subject string) (domain.CaptionFact, bool) {
	if strings.Join(strings.Fields(subject), " ") == "" {
		return domain.CaptionFact{}, false
	}
	var best domain.CaptionFact
	found := false
	for _, p := range posts {
		for _, m := range selfIntro.FindAllStringSubmatch(p.Caption, -1) {
			name := strings.Trim(strings.TrimSpace(m[1]), ".,;:")
			if !ExtendsName(name, subject) {
				continue
			}
			if found && len(strings.Fields(name)) <= len(strings.Fields(best.Value)) {
				continue
			}
			best = fact(p, domain.CaptionPerson, name, "identity", strings.TrimSpace(m[0]), true, "A scammer can use your full name to sound like someone who knows you.", domain.CaptionFromSelfStated)
			found = true
		}
	}
	return best, found
}

// SelfStatedName returns just the name from SelfStatedFact, or "".
func SelfStatedName(posts []Post, subject string) string {
	f, ok := SelfStatedFact(posts, subject)
	if !ok {
		return ""
	}
	return f.Value
}

// ExtendsName reports whether name begins with the subject's tokens and has
// more of them, so a caption states the owner's fuller name rather than
// repeating it or naming someone who shares a first name.
func ExtendsName(name, subject string) bool {
	subject = strings.ToLower(strings.Join(strings.Fields(subject), " "))
	if subject == "" {
		return false
	}
	name = strings.ToLower(strings.Join(strings.Fields(name), " "))
	return name != subject && strings.HasPrefix(name, subject+" ")
}

// clip cuts a string to at most n bytes without splitting a character.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.TrimSpace(s[:n])
}

// Unread returns the posts whose captions no earlier successful reading by a
// model covered, so a Deep Search that continues an account reads only the
// posts it has not read before.
func Unread(c domain.Case, posts []Post) []Post {
	read := map[string]bool{}
	for _, r := range c.CaptionReads {
		for _, u := range r.ReadPosts {
			read[u] = true
		}
	}
	var out []Post
	for _, p := range posts {
		if !read[p.URL] {
			out = append(out, p)
		}
	}
	return out
}
