package webui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
)

// addedBasis marks a page the subject added themselves.
const addedBasis = "Added by the person assessed"

// accountURL checks an address the subject typed for one of their own
// accounts: a public http(s) page with a host and no login in it. A bare
// "instagram.com/name" gets https:// in front.
func accountURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 || strings.ContainsAny(raw, " \t\r\n") {
		return "", fmt.Errorf("Paste the full link to your account, such as https://www.instagram.com/yourname.")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || !strings.Contains(u.Hostname(), ".") {
		return "", fmt.Errorf("Paste the full link to your account, such as https://www.instagram.com/yourname.")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasPrefix(host, "127.") || host == "0.0.0.0" {
		return "", fmt.Errorf("Use a link to a public page.")
	}
	u.Scheme, u.Host, u.Fragment = "https", strings.ToLower(u.Host), ""
	return u.String(), nil
}

// addAccount adds a page the subject says is theirs and that the search did
// not find. It joins the case as a confirmed candidate, so the score counts
// it as one of their pages and Deep Search reads it. A page already in the
// case is marked as theirs instead of added twice.
func addAccount(c domain.Case, link string, at time.Time) (domain.Case, string, error) {
	sum := sha256.Sum256([]byte(pageKey(link)))
	id := "added-" + hex.EncodeToString(sum[:8])
	found := ""
	for _, p := range c.Candidates {
		if pageKey(p.ProfileURL) == pageKey(link) {
			found = p.ID
		}
	}
	out := c
	if found == "" {
		found = id
		handle := ""
		label := strings.TrimPrefix(strings.TrimPrefix(link, "https://"), "www.")
		if u, err := url.Parse(link); err == nil {
			if parts := strings.Split(strings.Trim(u.Path, "/"), "/"); pageHandle(link, "") != "" && len(parts) > 0 {
				handle = strings.TrimPrefix(parts[0], "@")
				if parts[0] == "in" && len(parts) > 1 {
					handle = parts[1]
				}
				label = "@" + handle
			}
		}
		out.Candidates = append(append([]domain.Candidate(nil), c.Candidates...), domain.Candidate{
			ID: id, ProfileURL: link, Username: handle, Label: label, RequiresReview: true, Decision: "PENDING",
			DiscoveryBasis: addedBasis, Matches: []string{}, Contradictions: []string{}, Missing: []string{},
		})
		// Earlier reviews listed every candidate of their time; the new page
		// did not exist yet, so it is recorded there as not reviewed.
		out.IdentityReviews = append([]domain.IdentityReview(nil), c.IdentityReviews...)
		for i, review := range out.IdentityReviews {
			out.IdentityReviews[i].Decisions = append(append([]domain.CandidateDecision(nil), review.Decisions...), domain.CandidateDecision{CandidateID: id, Decision: "PENDING"})
		}
	}
	decisions := make([]domain.CandidateDecision, 0, len(out.Candidates))
	for _, p := range out.Candidates {
		decision := p.Decision
		if p.ID == found {
			decision = "CONFIRM"
		}
		decisions = append(decisions, domain.CandidateDecision{CandidateID: p.ID, Decision: decision})
	}
	reviewed, err := identity.Review(out, decisions, "Account added by the person assessed: "+link, at)
	return reviewed, found, err
}

// addAccounts saves a page the subject added as a new snapshot; the parent
// snapshot is never modified.
func (s *Server) addAccounts(w http.ResponseWriter, r *http.Request) {
	var input struct {
		URL string `json:"url"`
	}
	if err := decode(w, r, &input, 1<<14); err != nil {
		problem(w, 400, err.Error())
		return
	}
	link, err := accountURL(input.URL)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	parent := r.PathValue("id")
	c, err := s.read(parent)
	if err != nil {
		problem(w, 404, "Snapshot not found.")
		return
	}
	c, added, err := addAccount(c, link, time.Now())
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	id, err := randomID(12)
	if err != nil {
		problem(w, 500, "Could not create a snapshot ID.")
		return
	}
	if err = s.save(id, c, Audit{Action: "add-account", At: time.Now().UTC().Format(time.RFC3339), Parent: parent, Rules: "Account added by the person assessed: " + link}); err != nil {
		problem(w, 500, err.Error())
		return
	}
	v, err := s.view(id, c)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	v.Added = added
	reply(w, 201, v)
}

// letters keeps the letters of s, lowercased: "Haikal Satrio" and
// "haikal_satrio" both become "haikalsatrio".
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// handleHosts are sites whose first path part names the account, and the
// path parts that name a site section instead.
var handleHosts = map[string]bool{
	"instagram.com": true, "github.com": true, "x.com": true, "twitter.com": true, "tiktok.com": true,
	"youtube.com": true, "facebook.com": true, "pinterest.com": true, "huggingface.co": true, "medium.com": true,
	"threads.net": true, "threads.com": true, "dev.to": true, "gitlab.com": true, "bsky.app": true,
}
var siteSections = map[string]bool{
	"p": true, "reel": true, "reels": true, "stories": true, "explore": true, "groups": true, "events": true,
	"pages": true, "watch": true, "about": true, "search": true, "hashtag": true, "share": true, "login": true,
	"profile": true, "people": true, "photo": true, "photos": true, "status": true, "i": true, "home": true,
	"topics": true, "orgs": true, "features": true, "marketplace": true, "permalink.php": true, "story.php": true,
}

// pageHandle is the account a page belongs to, in letters only: the
// username a collector read, or the account named by the address, as in
// github.com/HaikalSatrio/NodeTrust or a LinkedIn post by
// linkedin.com/posts/haikal-satrio-49366b26b_....
func pageHandle(raw, username string) string {
	if h := letters(username); len(h) >= 3 {
		return h
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	for _, prefix := range []string{"web.", "m.", "id.", "en."} {
		host = strings.TrimPrefix(host, prefix)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	first := ""
	if len(parts) > 0 {
		first = strings.TrimPrefix(parts[0], "@")
	}
	switch {
	case strings.HasSuffix(host, "linkedin.com") && len(parts) >= 2 && parts[0] == "in":
		first = parts[1]
	case strings.HasSuffix(host, "linkedin.com") && len(parts) >= 2 && parts[0] == "posts":
		first, _, _ = strings.Cut(parts[1], "_")
	case strings.HasSuffix(host, "reddit.com") && len(parts) >= 2 && (parts[0] == "user" || parts[0] == "u"):
		first = parts[1]
	case !handleHosts[host] || siteSections[strings.ToLower(first)]:
		return ""
	}
	if h := letters(first); len(h) >= 3 {
		return h
	}
	return ""
}
