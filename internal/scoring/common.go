package scoring

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/clues"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/curation"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/pagekind"
)

// ChannelToken is the scenario prerequisite name that means "reachable through
// any contact channel": email, phone, or a messaging account. A policy uses it
// in place of one contact type so a person reached by WhatsApp or DM is not
// treated as unreachable just because no email is public.
const ChannelToken = "channel"

// DirectMessageCategory is listed among a scenario's met prerequisites when
// the channel is a confirmed own account that strangers can message. It names
// no fact category, so remediation cannot hide it; only the account's message
// settings close it.
const DirectMessageCategory = "direct_message"

// scenarioSupport is the share of a scenario's story prerequisites that is
// public, and zero while no channel exists at all.
//
// The channel is a gate, not a point of support. Counting it in the
// denominator used to mean one public detail plus a direct message read as
// two thirds of a scene: a person whose only public fact was a city had an
// open courier pretext, and the narrator then wrote a story from a single
// value. A message still needs a way to arrive, so an unmet channel closes the
// scenario outright; a met channel adds nothing, so the story has to stand on
// its own facts. A policy that lists the channel alone is complete whenever
// the person is reachable.
func scenarioSupport(met, total int, channelMet bool) float64 {
	if !channelMet {
		return 0
	}
	if total == 0 {
		return 1
	}
	return float64(met) / float64(total)
}

// storyPrerequisite reports whether a prerequisite names a fact that carries
// the pretext, as opposed to the channel that delivers it.
func storyPrerequisite(t string) bool { return t != ChannelToken }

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

// postPlatform reports whether a social evidence type belongs to a platform
// the collectors write posts for.
func postPlatform(t string) bool {
	for _, platform := range []string{"instagram", "bluesky", "reddit", "devto", "threads", "x", "facebook"} {
		if strings.HasPrefix(t, platform+"_") {
			return true
		}
	}
	return false
}

// captionClueKind maps a caption fact kind to the clue kind the policy scores.
// A person counts as a professional or a personal relationship from the
// relation the text states; a place is a residence only when the text says the
// subject lives there, otherwise it is somewhere they visited; an organization
// is a workplace label. Plans and routines have no scoring category yet: they
// stay for the report, the follow-up search and the narrator.
func captionClueKind(f domain.CaptionFact) string {
	switch f.Kind {
	case domain.CaptionPerson:
		switch domain.RelationClass(f.Relation) {
		case "professional":
			return "professional_relationship"
		case "personal":
			return "personal_relationship"
		}
	case domain.CaptionPlace:
		if residenceRelation.MatchString(f.Relation) {
			return "location_label"
		}
		return "place_visited"
	case domain.CaptionOrganization:
		return "organization_label"
	case domain.CaptionEvent:
		return "event_label"
	case domain.CaptionSchool:
		return "education"
	case domain.CaptionHobby:
		return "hobby"
	case domain.CaptionWorkplace:
		return "workplace"
	}
	return ""
}

// captionClues turns the useful details read from the subject's own posts and
// collected pages into clues of their profile, with the source as evidence.
func captionClues(c domain.Case) []clues.Clue {
	var out []clues.Clue
	texts := map[string]string{}
	for _, e := range c.Evidence {
		texts[e.ID] = e.Value
	}
	for _, raw := range c.CaptionFacts {
		if !raw.Useful {
			continue
		}
		for _, f := range curation.Facts(raw) {
			kind := captionClueKind(f)
			if kind == "" || !curation.Curated(f) {
				continue
			}
			if kind = checkedCaptionKind(kind, f, texts[f.EvidenceID]); kind == "" {
				continue
			}
			value := f.Value
			if kind == "place_visited" || kind == "location_label" {
				// A location tag often names the account before the place
				// ("@shop Green Lake City"); the mention is not the place.
				value = clues.StripLeadingHandles(value)
				if strings.IndexFunc(value, unicode.IsLetter) < 0 {
					continue
				}
			}
			out = append(out, clues.Clue{CandidateID: f.CandidateID, Kind: kind, Value: value, Quote: f.Quote, Rule: "caption-" + f.Source, Scope: clues.ScopeProfile, EvidenceIDs: []string{f.EvidenceID}, PublishedAt: f.PublishedAt})
		}
	}
	return out
}

// checkedCaptionKind corrects what a small model often gets wrong when it
// sorts a caption: an event's organizer ("diselenggarakan oleh @techcomfest")
// is not where the subject works or studies, a bare @account is no workplace,
// and a campus named as a place ("from Binus University") is where they
// study, not where they are. It returns "" to leave the reading out.
func checkedCaptionKind(kind string, f domain.CaptionFact, source string) string {
	value := strings.TrimSpace(f.Value)
	switch kind {
	case "workplace", "education", "organization_label":
		if strings.HasPrefix(value, "@") && kind == "workplace" {
			return ""
		}
		for _, text := range []string{source, f.Quote} {
			if clues.Organizer(text, value) {
				return ""
			}
		}
	case "location_label", "place_visited":
		if campusWord.MatchString(value) {
			return "education"
		}
	}
	return kind
}

var campusWord = regexp.MustCompile(`(?i)\b(universit\w*|institut\w*|college|politeknik|polytechnic|sekolah|school|fakultas|faculty|kampus|campus)\b`)

// residenceRelation is a caption's stated tie between the subject and a place:
// only where they live or are based counts as their location. A trip, a meal,
// a shop or a post's location tag is somewhere they went, not their home.
var residenceRelation = regexp.MustCompile(`(?i)\b(liv(?:e|es|ed|ing)|tinggal|domisili|berdomisili|based|hometown|kota asal|alamat|address|berasal|resid(?:e|es|ing|ence))\b`)
