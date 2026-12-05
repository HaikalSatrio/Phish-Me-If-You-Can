package scoring

import (
	"sort"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/clues"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/pagekind"
)

// ChannelToken is the scenario prerequisite name that means "reachable through
// any contact channel": email, phone, or a messaging account. A policy uses it
// in place of one contact type so a person reached by WhatsApp or DM is not
// treated as unreachable just because no email is public.
const ChannelToken = "channel"

// outletPage is the text of one encyclopedia or news page that names the
// subject, folded the way clue values are.
type outletPage struct {
	kind, host, text string
}

// publications returns, for a value, the encyclopedia and news sites among
// the collected pages that name the subject and carry the value. Each site
// counts once however many of its articles were read. A page that does not
// name the subject is about someone else and says nothing about how widely
// the subject's details are known.
func publications(c domain.Case) func(value string) (encyclopedias, press []string) {
	mentions := clues.Mentions(c)
	byCandidate := map[string][]string{}
	for _, e := range c.Evidence {
		if e.SupersededBy == "" && e.Status == "OBSERVED" && strings.TrimSpace(e.Value) != "" {
			byCandidate[e.CandidateID] = append(byCandidate[e.CandidateID], e.Value)
		}
	}
	var pages []outletPage
	for _, cand := range c.Candidates {
		if cand.Decision == "REJECT" {
			continue
		}
		kind, host := pagekind.OutletHost(cand.ProfileURL)
		if kind == "" {
			continue
		}
		raw := strings.Join(byCandidate[cand.ID], "\n")
		if !mentions(raw) {
			continue
		}
		pages = append(pages, outletPage{kind: kind, host: host, text: " " + clues.Fold(raw) + " "})
	}
	return func(value string) ([]string, []string) {
		v := clues.Fold(value)
		if len(pages) == 0 || len([]rune(v)) < 4 {
			return nil, nil
		}
		v = " " + v + " "
		seen := map[string]bool{}
		var enc, press []string
		for _, p := range pages {
			if seen[p.host] || !strings.Contains(p.text, v) {
				continue
			}
			seen[p.host] = true
			if p.kind == pagekind.Encyclopedia {
				enc = append(enc, p.host)
			} else {
				press = append(press, p.host)
			}
		}
		sort.Strings(enc)
		sort.Strings(press)
		return enc, press
	}
}

// common reports whether a detail is published widely enough under the
// policy to be common knowledge, and where.
func common(p *domain.CommonKnowledgePolicy, encyclopedias, press []string) ([]string, bool) {
	if p == nil {
		return nil, false
	}
	if (p.Encyclopedia > 0 && len(encyclopedias) >= p.Encyclopedia) || (p.Press > 0 && len(press) >= p.Press) {
		return append(append([]string(nil), encyclopedias...), press...), true
	}
	return nil, false
}

// publishedOn lists the encyclopedia and news sites whose pages the subject
// confirmed are about them, when they are enough to make the subject a
// public figure. Only confirmed pages count: an article about a namesake
// must not tell an ordinary person that they are famous.
func publishedOn(c domain.Case, states map[string]string, p *domain.CommonKnowledgePolicy) []string {
	var enc, press []string
	seen := map[string]bool{}
	for _, cand := range c.Candidates {
		kind, host := pagekind.OutletHost(cand.ProfileURL)
		if kind == "" || seen[host] || states[cand.ID] != "ACCEPTED" {
			continue
		}
		seen[host] = true
		if kind == pagekind.Encyclopedia {
			enc = append(enc, host)
		} else {
			press = append(press, host)
		}
	}
	sort.Strings(enc)
	sort.Strings(press)
	hosts, ok := common(p, enc, press)
	if !ok {
		return nil
	}
	return hosts
}

// captionKinds maps a caption fact kind to the clue kind the policy scores.
// Places, people, groups and plans have no scoring category yet; they are
// kept for the report, the follow-up search and the narrator.
var captionKinds = map[string]string{
	domain.CaptionEvent:     "event_label",
	domain.CaptionSchool:    "education",
	domain.CaptionHobby:     "hobby",
	domain.CaptionWorkplace: "workplace",
}

// captionClues turns the useful details read from the subject's own posts
// into clues of their profile, with the post as evidence.
func captionClues(c domain.Case) []clues.Clue {
	var out []clues.Clue
	for _, f := range c.CaptionFacts {
		kind, ok := captionKinds[f.Kind]
		if !f.Useful || !ok {
			continue
		}
		out = append(out, clues.Clue{CandidateID: f.CandidateID, Kind: kind, Value: f.Value, Quote: f.Quote, Rule: "caption-" + f.Source, Scope: clues.ScopeProfile, EvidenceIDs: []string{f.EvidenceID}})
	}
	return out
}
