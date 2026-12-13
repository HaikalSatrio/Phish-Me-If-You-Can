package report

import (
	"fmt"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
)

// commitEmailRule marks evidence read from the author field of a public Git
// commit (internal/collector/github_commits.go).
const commitEmailRule = "github-commit-email-v1"

// emailPlaces records where each email address was seen: the commits that
// carry it, and the candidates whose own pages show it.
type emailPlaces struct {
	commits map[string][]string
	pages   map[string]map[string]bool
}

func emailKey(value string) string { return strings.ToLower(clean(value)) }

func findEmailPlaces(c domain.Case) emailPlaces {
	places := emailPlaces{commits: map[string][]string{}, pages: map[string]map[string]bool{}}
	for _, e := range c.Evidence {
		if e.Type != "email" && e.Type != "page_email" || e.Status != "OBSERVED" || e.SupersededBy != "" {
			continue
		}
		key := emailKey(e.Value)
		for _, s := range e.Sources {
			if s.Rule != commitEmailRule || s.URL == "" {
				if places.pages[key] == nil {
					places.pages[key] = map[string]bool{}
				}
				places.pages[key][e.CandidateID] = true
				continue
			}
			known := false
			for _, u := range places.commits[key] {
				known = known || u == s.URL
			}
			if !known {
				places.commits[key] = append(places.commits[key], s.URL)
			}
		}
	}
	return places
}

func (p emailPlaces) inCommits(value string) bool {
	_, ok := p.commits[emailKey(value)]
	return ok
}

// onPage reports whether a candidate's page shows the value. An address read
// only from Git commits hangs off the GitHub account, but the profile page may
// not show it, so neither "Found on your GitHub profile" nor "remove it from
// the page" applies to it.
func (p emailPlaces) onPage(candidateID, value string) bool {
	return !p.inCommits(value) || p.pages[emailKey(value)][candidateID]
}

// add records one attributed fact. Values and pages that only Git commits
// show are kept apart, so the page steps do not name them.
func (t *findingTotals) add(category, candidateID, value string, emails emailPlaces) {
	if t.seen == nil {
		t.seen, t.idSeen, t.pageSeen, t.pageIDSeen = map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	}
	k := dedupeKey(category, value, t.bucket)
	if !t.seen[k] {
		t.seen[k] = true
		t.values = append(t.values, value)
	}
	if !t.idSeen[candidateID] {
		t.idSeen[candidateID] = true
		t.ids = append(t.ids, candidateID)
	}
	if !emails.onPage(candidateID, value) {
		return
	}
	if !t.pageSeen[k] {
		t.pageSeen[k] = true
		t.pageValues = append(t.pageValues, value)
	}
	if !t.pageIDSeen[candidateID] {
		t.pageIDSeen[candidateID] = true
		t.pageIDs = append(t.pageIDs, candidateID)
	}
}

// where says where a finding's values were found, naming public Git commits
// as their own place.
func (p emailPlaces) where(t *findingTotals, cards map[string]identity.ReviewCard) string {
	if len(t.pageIDs) == 0 {
		return "Found in your public GitHub commits."
	}
	where := "Found on " + whereFound(t.pageIDs, cards)
	for _, v := range t.values {
		if p.inCommits(v) {
			return where + " and in your public GitHub commits."
		}
	}
	return where + "."
}

// contactSteps is the step that hides contact details on pages, followed by
// the separate fix for email addresses written into public Git commits.
// "Remove it from the page" does not work there: the address is part of each
// commit, so the fix is GitHub's private email setting for new commits.
func (p emailPlaces) contactSteps(t *findingTotals, places func([]string) []Place) []Step {
	var out []Step
	if len(t.pageValues) > 0 {
		title := t.bucket.title
		if len(t.pageValues) > 1 && t.bucket.plural != "" {
			title = t.bucket.plural
		}
		out = append(out, Step{
			Text:   fmt.Sprintf("Remove %s from %s, or make %s private.", strings.ToLower(title[:1])+title[1:], pages(len(t.pageIDs)), them(len(t.pageIDs))),
			Reason: "Strangers then can't contact you directly with a scam.",
			Places: places(t.pageIDs),
		})
	}
	return p.withCommitStep(out, t.values)
}

// hideSteps is the step of the minimum-removal plan for one kind of
// information, followed by the Git commit fix when it applies.
func (p emailPlaces) hideSteps(t *findingTotals, places func([]string) []Place) []Step {
	var out []Step
	if values := t.pageValues; len(values) > 0 {
		more := ""
		if len(values) > 3 {
			more = fmt.Sprintf(" and %d more", len(values)-3)
			values = values[:3]
		}
		at := places(t.pageIDs)
		out = append(out, Step{
			Text:   fmt.Sprintf("Hide or remove %s (%s%s) on %s.", strings.ToLower(t.bucket.title[:1])+t.bucket.title[1:], strings.Join(values, ", "), more, pages(len(at))),
			Places: at,
		})
	}
	return p.withCommitStep(out, t.values)
}

func (p emailPlaces) withCommitStep(steps []Step, values []string) []Step {
	var inCommits, urls []string
	for _, v := range values {
		if commits, ok := p.commits[emailKey(v)]; ok {
			inCommits = append(inCommits, v)
			urls = append(urls, commits...)
		}
	}
	if len(inCommits) == 0 {
		return steps
	}
	return append(steps, commitEmailStep(inCommits, urls))
}

func commitEmailStep(values, urls []string) Step {
	places := []Place{}
	seen := map[string]bool{}
	for _, u := range urls {
		if seen[u] || len(places) == 3 {
			continue
		}
		seen[u] = true
		kind, _ := sourceKind(u)
		places = append(places, Place{Name: "GitHub commit", Kind: kind, URL: u})
	}
	subject := "Your email address (" + values[0] + ") is"
	if len(values) > 1 {
		subject = "Your email addresses (" + strings.Join(values, ", ") + ") are"
	}
	return Step{
		Text:   subject + " written into your public Git commits. On GitHub, open Settings → Emails, turn on \"Keep my email addresses private\" and \"Block command line pushes that expose my email\", then set git's user.email to the noreply address shown there.",
		Reason: "New commits then carry the noreply address. Old commits keep the old one unless their history is rewritten, so treat that address as public and be wary of unexpected emails to it.",
		Places: places,
	}
}
