package report

import (
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// commitEmailRule marks evidence read from the author field of a public Git
// commit (internal/collector/github_commits.go).
const commitEmailRule = "github-commit-email-v1"

// emailPlaces records where each email address was seen: the commits that
// carry it, and whether any other page shows it too.
type emailPlaces struct {
	commits   map[string][]string
	elsewhere map[string]bool
}

func emailKey(value string) string { return strings.ToLower(clean(value)) }

func findEmailPlaces(c domain.Case) emailPlaces {
	places := emailPlaces{commits: map[string][]string{}, elsewhere: map[string]bool{}}
	for _, e := range c.Evidence {
		if e.Type != "email" && e.Type != "page_email" || e.Status != "OBSERVED" || e.SupersededBy != "" {
			continue
		}
		key := emailKey(e.Value)
		for _, s := range e.Sources {
			if s.Rule != commitEmailRule || s.URL == "" {
				places.elsewhere[key] = true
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

// commitEmailSteps gives an email address found in Git commits its own fix.
// "Remove it from the page" does not work there: the address is part of each
// commit, so the fix is GitHub's private email setting for new commits. The
// usual step stays when an address also appears on another page.
func commitEmailSteps(steps []Step, places emailPlaces) []Step {
	if len(places.commits) == 0 {
		return steps
	}
	out := make([]Step, 0, len(steps)+1)
	added := false
	for _, s := range steps {
		if s.kind != "email" || added {
			out = append(out, s)
			continue
		}
		var inCommits, urls []string
		keep := false
		for _, v := range s.values {
			key := emailKey(v)
			commits, ok := places.commits[key]
			if ok {
				inCommits = append(inCommits, v)
				urls = append(urls, commits...)
			}
			keep = keep || !ok || places.elsewhere[key]
		}
		if len(inCommits) == 0 {
			out = append(out, s)
			continue
		}
		if keep {
			out = append(out, s)
		}
		out = append(out, commitEmailStep(inCommits, urls))
		added = true
	}
	return out
}

// commitEmailFindings says where an email finding really comes from. The
// commits hang off the confirmed GitHub account, so the generic wording would
// send the person to their profile, which may not show the address at all.
func commitEmailFindings(findings []Finding, places emailPlaces) []Finding {
	if len(places.commits) == 0 {
		return findings
	}
	out := append([]Finding(nil), findings...)
	for i, f := range out {
		if f.Kind != "email" {
			continue
		}
		inCommits, onlyCommits := 0, true
		for _, v := range f.values {
			key := emailKey(v)
			if _, ok := places.commits[key]; ok {
				inCommits++
			}
			if _, ok := places.commits[key]; !ok || places.elsewhere[key] {
				onlyCommits = false
			}
		}
		switch {
		case inCommits == 0:
		case onlyCommits:
			out[i].Where = "Found in your public GitHub commits."
		case len(f.values) == 1:
			out[i].Where = strings.TrimSuffix(f.Where, ".") + " and in your public GitHub commits."
		default:
			out[i].Where += " Some are also written into your public GitHub commits."
		}
	}
	return out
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
		kind:   "email",
		values: values,
	}
}
