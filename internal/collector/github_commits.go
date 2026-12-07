package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// A Deep Search of a confirmed GitHub account reads the author email of the
// account's own public commits. Git stores that address in every commit, and
// the public API returns it without a login or token, so it is often the most
// direct contact detail a stranger can find for a developer, even when the
// profile itself shows no email.
//
// The read is small: one request lists the account's own repositories and one
// request per repository lists its commits, at most githubCommitRepos of them,
// so it fits the 60 requests an hour GitHub allows without a token.
const (
	githubCommitRepos    = 3
	githubCommitsPerRepo = 30
	githubCommitRequests = 1 + githubCommitRepos
	githubCommitRule     = "github-commit-email-v1"
)

// commitEmail is one author address and the first commit that showed it.
type commitEmail struct {
	Address string
	Source  FactSource
}

type commitRead struct {
	Emails   []commitEmail
	Receipts []domain.CollectionReceipt
	Events   []Event
	Requests int
	Status   string
	blocked  bool
	failed   bool
}

// CommitEmails lists the author emails of login's public commits in its own
// non-fork repositories. Only commits GitHub itself linked to login count:
// GitHub links a commit to an account only when its author email is one of
// that account's addresses, so an email from someone else's commit in the
// same repository is never attributed to the subject. GitHub's private
// noreply addresses and machine-local addresses are skipped.
func (g *GitHub) CommitEmails(ctx context.Context, login string, budget int) commitRead {
	read := commitRead{Status: "EMPTY"}
	if !ValidLogin(login) || budget < 1 {
		read.Status = "FAILED"
		read.Events = append(read.Events, Event{"github:commits", "FAILED", "A valid GitHub login and request budget are required"})
		return read
	}
	var repos []struct {
		Name  string `json:"name"`
		Fork  bool   `json:"fork"`
		Size  int    `json:"size"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	path := "/users/" + url.PathEscape(login) + "/repos?" + url.Values{"type": {"owner"}, "sort": {"pushed"}, "per_page": {"10"}}.Encode()
	if !g.readJSON(ctx, &read, path, "github-repos-v1", &repos) {
		return read
	}
	names := []string{}
	for _, repo := range repos {
		// A fork's history is mostly other people's commits, and an empty
		// repository has none, so neither is worth a request.
		if repo.Fork || repo.Size == 0 || !strings.EqualFold(repo.Owner.Login, login) || !validRepoName(repo.Name) {
			continue
		}
		names = append(names, repo.Name)
		if len(names) == githubCommitRepos {
			break
		}
	}
	seen := map[string]bool{}
	commits := 0
	for _, name := range names {
		if read.Requests >= budget || ctx.Err() != nil {
			read.Events = append(read.Events, Event{"github:commits", "NOT_CHECKED", "Request budget or cancellation stopped the commit read"})
			break
		}
		var list []struct {
			SHA     string `json:"sha"`
			HTMLURL string `json:"html_url"`
			Commit  struct {
				Author struct {
					Email string `json:"email"`
				} `json:"author"`
			} `json:"commit"`
			Author *struct {
				Login string `json:"login"`
			} `json:"author"`
		}
		api := "/repos/" + url.PathEscape(login) + "/" + url.PathEscape(name) + "/commits?" + url.Values{"author": {login}, "per_page": {fmt.Sprint(githubCommitsPerRepo)}}.Encode()
		receipt := len(read.Receipts)
		if !g.readJSON(ctx, &read, api, "github-commits-v1", &list) {
			if read.blocked {
				break
			}
			continue
		}
		for _, c := range list {
			if c.Author == nil || !strings.EqualFold(c.Author.Login, login) {
				continue
			}
			commits++
			address, ok := publicCommitEmail(c.Commit.Author.Email)
			if !ok || seen[address] {
				continue
			}
			seen[address] = true
			source := FactSource{URL: c.HTMLURL, RequestURL: read.Receipts[receipt].URL, ObservedAt: read.Receipts[receipt].ObservedAt, ResponseSHA256: read.Receipts[receipt].ResponseSHA256, Rule: githubCommitRule}
			if !strings.HasPrefix(source.URL, "https://github.com/") {
				source.URL = "https://github.com/" + url.PathEscape(login) + "/" + url.PathEscape(name) + "/commit/" + url.PathEscape(c.SHA)
			}
			read.Emails = append(read.Emails, commitEmail{Address: address, Source: source})
		}
	}
	read.settle()
	detail := fmt.Sprintf("Read %d commits by @%s in %d public repositories; %d public author email(s)", commits, login, len(names), len(read.Emails))
	read.Events = append(read.Events, Event{"github:commits", read.Status, detail})
	return read
}

// readJSON fetches one API path, records its receipt, and parses the body.
func (g *GitHub) readJSON(ctx context.Context, read *commitRead, path, rule string, out any) bool {
	body, status, detail := g.fetch(ctx, path)
	read.Requests++
	receipt := domain.CollectionReceipt{Platform: "github", URL: g.base + path, Rule: rule, ObservedAt: time.Now().UTC().Format(time.RFC3339), Status: status, Reason: detail}
	if status == "SUCCESS" {
		receipt.Bytes, receipt.ResponseSHA256 = len(body), hashBody(body)
		if json.Unmarshal(body, out) != nil {
			receipt.Status, receipt.Reason = "FAILED", "Malformed API JSON"
		}
	}
	read.Receipts = append(read.Receipts, receipt)
	if receipt.Status != "SUCCESS" {
		read.Events = append(read.Events, Event{"github:commits", receipt.Status, receipt.Reason})
		read.blocked = read.blocked || receipt.Status == "BLOCKED"
		read.failed = read.failed || receipt.Status != "EMPTY"
		read.settle()
		return false
	}
	return true
}

// settle sets the overall status: a rate limit or login wall wins, then any
// email found, then a failure that may have hidden one, then a clean empty.
func (read *commitRead) settle() {
	switch {
	case read.blocked:
		read.Status = "BLOCKED"
	case len(read.Emails) > 0:
		read.Status = "SUCCESS"
	case read.failed:
		read.Status = "FAILED"
	default:
		read.Status = "EMPTY"
	}
}

func validRepoName(name string) bool {
	if name == "" || len(name) > 100 || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// publicCommitEmail returns the normalized address when it can reach a real
// mailbox: GitHub's noreply addresses (the fix this finding recommends) and
// machine-local defaults such as user@laptop.local are not exposure.
func publicCommitEmail(raw string) (string, bool) {
	address, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil || address.Address != strings.TrimSpace(raw) {
		return "", false
	}
	email := strings.ToLower(address.Address)
	at := strings.LastIndex(email, "@")
	if at < 1 {
		return "", false
	}
	host := email[at+1:]
	if host == "users.noreply.github.com" || email == "noreply@github.com" || !strings.Contains(host, ".") {
		return "", false
	}
	for _, local := range []string{".local", ".localdomain", ".lan", ".home", ".internal", ".invalid", ".localhost", ".(none)"} {
		if strings.HasSuffix(host, local) {
			return "", false
		}
	}
	return email, true
}

// withCommitEmails adds the commit emails to the collected profile of the
// GitHub account, or to a minimal profile when the profile page itself could
// not be read, so the confirmed candidate still receives the evidence.
func withCommitEmails(r Result, read commitRead, login, profileURL string) Result {
	// Like the social post reads, the proof of each email travels in its fact
	// source (commit URL, API request URL, response hash), not as a separate
	// receipt: a case must not hold a receipt without matching evidence, and
	// the repository list request yields none.
	r.Requests += read.Requests
	r.Events = append(r.Events, read.Events...)
	if read.Status == "BLOCKED" || read.Status == "FAILED" {
		r.Incomplete = true
	}
	if len(read.Emails) == 0 {
		return r
	}
	index := -1
	for i, p := range r.Profiles {
		if platform, handle, ok := AccountRoute(p.URL); ok && platform == "github" && strings.EqualFold(handle, login) {
			index = i
			break
		}
	}
	if index < 0 {
		r.Profiles = append(r.Profiles, Profile{Key: keyFor("web", profileURL), Platform: "github", URL: profileURL, SourceURL: profileURL, Login: login})
		index = len(r.Profiles) - 1
		r.Status = "SUCCESS"
	}
	// Copy before adding, so a profile shared with the caller is not changed.
	r.Profiles = append([]Profile(nil), r.Profiles...)
	p := &r.Profiles[index]
	p.Facts = append([]Fact(nil), p.Facts...)
	sources := make(map[string]FactSource, len(p.FactSources)+len(read.Emails))
	for k, v := range p.FactSources {
		sources[k] = v
	}
	p.FactSources = sources
	for _, e := range read.Emails {
		p.Facts = append(p.Facts, Fact{Type: "email", Value: e.Address})
		p.FactSources["email\x00"+e.Address] = e.Source
	}
	return r
}
