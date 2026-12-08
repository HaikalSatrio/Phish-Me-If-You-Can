package collector

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	ig "github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/instagram"
	"golang.org/x/text/unicode/norm"
)

// maxHandleChecks bounds direct handle checks per search. Each check costs one
// profile request plus up to max_posts post requests from the shared budget.
const maxHandleChecks = 3

var (
	slugID   = regexp.MustCompile(`^[a-z0-9]*[0-9][a-z0-9]*$`)
	slugNums = regexp.MustCompile(`^[0-9]+$`)
)

// slugNameWords reports whether every word of a slug looks like part of a
// person's name. A trailing numeric ID is already stripped before this runs;
// this rejects the remaining fragments that are not name words (a bare
// initial, a run of digits) so a single-word query cannot adopt a junk slug.
func slugNameWords(parts []string) bool {
	for _, part := range parts {
		if len([]rune(part)) < 2 || slugNums.MatchString(part) {
			return false
		}
	}
	return true
}

// handleWords folds a name or slug into ASCII lowercase words.
func handleWords(s string) []string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Fields(b.String())
}

// nameHandles lists likely handles for a person's name, most likely first.
// Handles already seen on name-matching profiles (such as a LinkedIn slug
// "first-last-1a2b3c") come before handles built from the name alone. Only
// handles made of the subject's own name words are returned.
//
// A one-word name is too ambiguous to guess a handle from on its own, so the
// name alone yields nothing. It still yields a handle when a profile this
// search already matched carries a slug that starts with that word, because
// the slug supplies the surname the query lacked ("haikal-satrio-49366b26b"
// for "Haikal" -> "haikal_satrio").
func nameHandles(name string, profiles []Profile) []string {
	words := handleWords(name)
	if len(words) == 0 {
		return nil
	}
	inName := map[string]bool{}
	for _, w := range words {
		inName[w] = true
	}
	out := []string{}
	add := func(h string) {
		if !ig.UsernamePattern.MatchString(h) || len(h) < 4 {
			return
		}
		for _, seen := range out {
			if seen == h {
				return
			}
		}
		out = append(out, h)
	}
	for _, p := range profiles {
		_, handle, ok := AccountRoute(p.URL)
		if !ok || !relevantResult(Query{Name: name}, profileText(p)) {
			continue
		}
		parts := handleWords(handle)
		if len(parts) > 2 && slugID.MatchString(parts[len(parts)-1]) {
			parts = parts[:len(parts)-1]
		}
		if len(words) == 1 {
			// Only a slug that begins with the supplied name may extend it,
			// and every word must look like part of a person's name: an ID
			// fragment or a one-letter initial is not the missing surname.
			if len(parts) >= 2 && parts[0] == words[0] && slugNameWords(parts) {
				add(strings.Join(parts, "_"))
			}
			continue
		}
		ownWords := len(parts) >= 2
		for _, part := range parts {
			ownWords = ownWords && inName[part]
		}
		if ownWords {
			add(strings.Join(parts, "_"))
		}
	}
	if len(words) < 2 {
		if len(out) == 0 {
			return nil
		}
		return out
	}
	first, second := words[0], words[1]
	add(first + "_" + second)
	add(first + second)
	add(first + "." + second)
	return out
}

func profileText(p Profile) string {
	text := []string{p.Name, p.Bio}
	for _, f := range p.Facts {
		text = append(text, f.Value)
	}
	return strings.Join(text, "\n")
}

var atMention = regexp.MustCompile(`@[A-Za-z0-9_.]+`)

// textWithoutHandles is profileText without @mentions and without the given
// handles. A handle built from the subject's name folds into the name's own
// words ("mira_example" reads as "mira example"), and Instagram repeats it in
// the page title, the username fact and post data, so leaving it in would let
// any account at that handle, or one that mentions a sibling guess, "name the
// subject". Only the account's own words may name the subject.
func textWithoutHandles(p Profile, handles []string) string {
	text := atMention.ReplaceAllString(profileText(p), " ")
	for _, h := range handles {
		if h == "" {
			continue
		}
		text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(h)).ReplaceAllString(text, " ")
	}
	return text
}

// checkNameHandles looks up Instagram handles built from the subject's name
// when search found no Instagram profile. Search indexes rarely list profiles
// whose display name differs from the legal name, so this is the only way to
// reach them without a username. A profile is kept only when its own name,
// bio or sampled captions name the subject; the handle alone proves nothing.
//
// A Deep Search from confirmed pages checks too, with the full name those
// pages carry: a search for "haikal" cannot guess a handle, but the confirmed
// LinkedIn profile of "Haikal Satrio" can, and without it the account is
// found only when a search engine happens to list one of its posts. It does
// not check when a confirmed page is already an Instagram account, and a
// plain search for one URL stays about that page.
func (d *Discovery) checkNameHandles(ctx context.Context, q Query, r *Result, attempted map[string]bool, seen map[string]int) {
	if d.page == nil || q.Username != "" || q.Purpose != "" || q.Platform != "" && q.Platform != "all" && q.Platform != "instagram" {
		return
	}
	if q.Focused && (q.URL == "" || seedsInstagram(q)) || !q.Focused && q.URL != "" {
		return
	}
	for _, p := range r.Profiles {
		if platform, _, ok := AccountRoute(p.URL); ok && platform == "instagram" {
			return
		}
	}
	handles := nameHandles(q.Name, r.Profiles)
	for i, handle := range handles {
		if i >= maxHandleChecks {
			break
		}
		op := "instagram:handle-check"
		raw := "https://www.instagram.com/" + url.PathEscape(handle) + "/"
		key := discoveryURLKey(raw)
		if attempted[key] {
			continue
		}
		budget := d.inspectionBudget(raw, q.Budget-r.Requests, 1)
		if ctx.Err() != nil || budget < 1 {
			r.Events = append(r.Events, Event{op, "NOT_CHECKED", fmt.Sprintf("@%s not checked: budget or session time exhausted", handle)})
			return
		}
		attempted[key] = true
		part := d.page.Collect(ctx, Query{URL: raw, Name: q.Name, Budget: budget, Limit: 1})
		if q.Focused {
			r.Research = append(r.Research, domain.ResearchStep{Action: "check_handle", URL: raw, Reason: "Instagram handle built from the confirmed name; kept only if the profile names the subject", Status: part.Status, Requests: part.Requests})
		}
		r.Requests += part.Requests
		r.Access = append(r.Access, part.Access...)
		if part.Status == "BLOCKED" {
			r.Events = append(r.Events, Event{op, "BLOCKED", fmt.Sprintf("@%s not checked: Instagram limited anonymous access; later handles skipped", handle)})
			return
		}
		if len(part.Profiles) == 0 {
			// Only an answer from Instagram says the handle has no public
			// profile; a network failure or cooldown says nothing about it.
			answered := false
			for _, a := range part.Access {
				answered = answered || a.Outcome == "RESPONSE"
			}
			if !answered {
				r.Events = append(r.Events, Event{op, "NOT_CHECKED", fmt.Sprintf("@%s not checked: Instagram was unreachable; later handles skipped", handle)})
				return
			}
			r.Events = append(r.Events, Event{op, "EMPTY", fmt.Sprintf("@%s: no public profile found", handle)})
			continue
		}
		p := part.Profiles[0]
		if !relevantResult(Query{Name: q.Name}, textWithoutHandles(p, append([]string{p.Login}, handles...))) {
			r.Events = append(r.Events, Event{op, "EMPTY", fmt.Sprintf("@%s exists but its name, bio and sampled posts do not name the subject; not kept", handle)})
			continue
		}
		r.Events = append(r.Events, append(part.Events, Event{op, "SUCCESS", fmt.Sprintf("@%s: profile text names the subject; ownership unverified", handle)})...)
		p.DiscoveryBasis = "handle built from the subject's name; profile text names the subject; ownership unverified"
		if len(r.Profiles) >= q.Limit {
			// A profile that names the subject outranks the weakest search link.
			rankResults(r.Profiles, q)
			r.Profiles = r.Profiles[:q.Limit-1]
		}
		attempted[discoveryURLKey(p.URL)] = true
		r.Profiles = append(r.Profiles, p)
		clear(seen)
		for i, kept := range r.Profiles {
			seen[discoveryURLKey(kept.URL)] = i
		}
		return
	}
}

// checkGitHubHandles looks up GitHub profiles whose login is built from the
// subject's name. Search indexes list a GitHub profile only when a page links
// it, so a developer whose repositories are never cited stays invisible
// without this. GitHub logins take letters, digits and hyphens, so of the
// handle guesses only the joined form ("haikalsatrio") is tried.
//
// A profile is kept only when the page's own name or bio names the subject:
// an existing account at a guessed login proves nothing about who owns it.
func (d *Discovery) checkGitHubHandles(ctx context.Context, q Query, r *Result, attempted map[string]bool, seen map[string]int) {
	if d.page == nil || q.Username != "" || q.Purpose != "" {
		return
	}
	if q.Platform != "" && q.Platform != "all" && q.Platform != "github" {
		return
	}
	for _, p := range r.Profiles {
		if platform, _, ok := AccountRoute(p.URL); ok && platform == "github" {
			return
		}
	}
	pattern := regexp.MustCompile(DirectAdapters()[0].UsernamePattern)
	for i, handle := range nameHandles(q.Name, r.Profiles) {
		if i >= maxHandleChecks {
			break
		}
		if !pattern.MatchString(handle) {
			continue
		}
		op := "github:handle-check"
		raw := "https://github.com/" + url.PathEscape(handle)
		key := discoveryURLKey(raw)
		if attempted[key] {
			continue
		}
		budget := d.inspectionBudget(raw, q.Budget-r.Requests, 1)
		if ctx.Err() != nil || budget < 1 {
			r.Events = append(r.Events, Event{op, "NOT_CHECKED", fmt.Sprintf("github.com/%s not checked: budget or session time exhausted", handle)})
			return
		}
		attempted[key] = true
		part := d.page.Collect(ctx, Query{URL: raw, Name: q.Name, Budget: budget, Limit: 1})
		if q.Focused {
			r.Research = append(r.Research, domain.ResearchStep{Action: "check_handle", URL: raw, Reason: "GitHub login built from the subject's name; kept only if the profile names the subject", Status: part.Status, Requests: part.Requests})
		}
		r.Requests += part.Requests
		r.Access = append(r.Access, part.Access...)
		if part.Status == "BLOCKED" {
			r.Events = append(r.Events, Event{op, "BLOCKED", fmt.Sprintf("github.com/%s not checked: GitHub limited anonymous access; later handles skipped", handle)})
			return
		}
		if len(part.Profiles) == 0 {
			answered := false
			for _, a := range part.Access {
				answered = answered || a.Outcome == "RESPONSE"
			}
			if !answered {
				r.Events = append(r.Events, Event{op, "NOT_CHECKED", fmt.Sprintf("github.com/%s not checked: GitHub was unreachable; later handles skipped", handle)})
				return
			}
			r.Events = append(r.Events, Event{op, "EMPTY", fmt.Sprintf("github.com/%s: no public profile found", handle)})
			continue
		}
		p := part.Profiles[0]
		if !relevantResult(Query{Name: q.Name}, textWithoutHandles(p, []string{p.Login})) {
			// The login is built from the subject's name, so the account is a
			// real lead even though nothing on it claims the name: a profile
			// with no display name and no bio states nothing either way. A
			// login spelling the subject's own name is name-derived evidence,
			// enough for review, never for an automatic identity claim.
			if handleSpellsName(p.Login, q.Name) {
				p.DiscoveryBasis = "login built from the subject's name; profile carries no display name or bio; ownership unverified"
				if len(r.Profiles) >= q.Limit {
					rankResults(r.Profiles, q)
					r.Profiles = r.Profiles[:q.Limit-1]
				}
				attempted[discoveryURLKey(p.URL)] = true
				r.Profiles = append(r.Profiles, p)
				clear(seen)
				for i, kept := range r.Profiles {
					seen[discoveryURLKey(kept.URL)] = i
				}
				r.Events = append(r.Events, append(part.Events, Event{op, "SUCCESS", fmt.Sprintf("github.com/%s: login spells the subject's name and no text contradicts it; ownership unverified", handle)})...)
				return
			}
			r.Events = append(r.Events, Event{op, "EMPTY", fmt.Sprintf("github.com/%s exists but its name and bio do not name the subject; not kept", handle)})
			continue
		}
		r.Events = append(r.Events, append(part.Events, Event{op, "SUCCESS", fmt.Sprintf("github.com/%s: profile text names the subject; ownership unverified", handle)})...)
		p.DiscoveryBasis = "handle built from the subject's name; profile text names the subject; ownership unverified"
		if len(r.Profiles) >= q.Limit {
			rankResults(r.Profiles, q)
			r.Profiles = r.Profiles[:q.Limit-1]
		}
		attempted[discoveryURLKey(p.URL)] = true
		r.Profiles = append(r.Profiles, p)
		clear(seen)
		for i, kept := range r.Profiles {
			seen[discoveryURLKey(kept.URL)] = i
		}
		return
	}
}

// handleSpellsName reports whether a login or slug spells the leading words of
// the subject's name as one run: "haikalsatrio" for "Haikal Satrio Dewandaru".
// A GitHub profile can carry no display name and no bio at all, so without
// this a real account of the subject states nothing and stays invisible. It is
// name-derived evidence, not proof of ownership, so the account enters review
// with that basis spelled out.
func handleSpellsName(handle, name string) bool {
	slug := strings.Join(handleWords(handle), "")
	if slug == "" {
		return false
	}
	words := handleWords(name)
	for n := len(words); n >= 2; n-- {
		if slug == strings.Join(words[:n], "") {
			return true
		}
	}
	return false
}

// Some engines (Brave through SearXNG) return click-tracking paths such as
// "/go/v1/..." with no host. Their titles still carry the platform's own
// "Name (@handle) • Instagram" form, which is enough to rebuild the profile URL.
var titledProfiles = []struct {
	platform string
	pattern  *regexp.Regexp
}{
	{"instagram", regexp.MustCompile(`\(@([A-Za-z0-9_.]{1,30})\)\s*(?:[•·|]\s*)?(?:Instagram|on Instagram)`)},
	{"instagram", regexp.MustCompile(`Instagram photos and videos from [^()]*\(@([A-Za-z0-9_.]{1,30})\)`)},
	{"threads", regexp.MustCompile(`\(@([A-Za-z0-9_.]{1,30})\)\s*[•·|]\s*Threads`)},
	{"tiktok", regexp.MustCompile(`\(@([A-Za-z0-9_.]{2,24})\)\s*(?:[•·|]\s*)?TikTok`)},
	{"x", regexp.MustCompile(`\(@([A-Za-z0-9_]{1,15})\)\s*/\s*X\b`)},
}

func recoverProfileURL(raw, title, content string) string {
	// A cloaked link ("http:///go/v1/..." or "http://go/v1/...") parses with
	// no public host; its title may still name the platform account.
	if u, err := url.Parse(raw); err == nil && publicHostname(u.Hostname()) {
		return raw
	}
	for _, text := range []string{title, content} {
		for _, known := range titledProfiles {
			if m := known.pattern.FindStringSubmatch(text); m != nil {
				if rebuilt, err := accountURL(known.platform, m[1]); err == nil {
					return rebuilt
				}
			}
		}
	}
	return raw
}

// seedsInstagram reports whether a Deep Search starts from an Instagram
// account, whose own profile is read instead of guessed.
func seedsInstagram(q Query) bool {
	for _, a := range q.Accounts {
		if strings.EqualFold(a.Platform, "instagram") {
			return true
		}
	}
	for _, raw := range append([]string{q.URL}, q.URLs...) {
		if platform, _, ok := AccountRoute(raw); ok && platform == "instagram" {
			return true
		}
	}
	return false
}
