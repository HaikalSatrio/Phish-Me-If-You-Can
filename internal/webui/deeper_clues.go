package webui

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/captions"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
)

type DeeperClues struct {
	Name       string `json:"name"`
	NameOrigin string `json:"name_origin"`
	Username   string `json:"username,omitempty"`
	Platform   string `json:"platform,omitempty"`
	Company    string `json:"company,omitempty"`
	Location   string `json:"location,omitempty"`
	Site       string `json:"site,omitempty"`
}

func candidateName(c domain.Case, seed domain.Candidate) string {
	names := []string{seed.DisplayName}
	titleName := func(title string) (string, bool) {
		if value, ok := profile.NameFromTitle(seed.ProfileURL, title); ok {
			return value, true
		}
		reference := c.Target.Name
		if c.Search != nil && c.Search.Name != "" {
			reference = c.Search.Name
		}
		for _, separator := range []string{" - ", " | ", " — ", " – "} {
			prefix, suffix, found := strings.Cut(title, separator)
			prefix = strings.TrimSpace(prefix)
			if !found || strings.TrimSpace(suffix) == "" || !profile.DisplayName(prefix) || len(strings.Fields(prefix)) < 2 {
				continue
			}
			if reference == "" || !(strings.EqualFold(prefix, reference) || strings.HasPrefix(strings.ToLower(prefix), strings.ToLower(strings.TrimSpace(reference))+" ")) {
				continue
			}
			valid := true
			for _, word := range strings.Fields(prefix) {
				for _, r := range word {
					valid = valid && unicode.IsUpper(r)
					break
				}
			}
			if valid {
				return prefix, true
			}
		}
		return "", false
	}
	if value, ok := titleName(seed.Label); ok {
		names = append(names, value)
	}
	for _, e := range c.Evidence {
		if e.CandidateID != seed.ID || e.Status != "OBSERVED" || e.SupersededBy != "" || len(e.Sources) == 0 {
			continue
		}
		if e.Type == "name" || e.Type == "profile_display_name" {
			names = append(names, e.Value)
		}
		if e.Type == "page_title" || e.Type == "search_title" {
			if value, ok := titleName(e.Value); ok {
				names = append(names, value)
			}
		}
	}
	fallback := ""
	for _, raw := range names {
		value, err := normalizeContextClue(raw)
		if err != nil || !evidence.Informative(value) || !profile.DisplayName(value) {
			continue
		}
		if len(strings.Fields(value)) > len(strings.Fields(fallback)) {
			fallback = value
		}
	}
	// A headline or profile card shortens a name ("Noya Dzakwan R.") while the
	// page text states the full one ("Perkenalkan saya Noya Dzakwan Rahman").
	// The stated form outranks the shortened form when it completes the same
	// person's name instead of naming someone else.
	if stated := statedName(c, seed); stated != "" {
		switch {
		case fallback == "":
			return stated
		case completesName(stated, fallback):
			return stated
		case headlineNoise(fallback) && !headlineNoise(stated):
			return stated
		}
	}
	return fallback
}

// selfIntroStatement matches the wording a person uses to introduce
// themselves in a public page or post. The name after it is read separately so
// a following sentence does not join the name.
var selfIntroStatement = regexp.MustCompile(`(?i)\b(?:perkenalkan(?:\s+nama)?(?:\s+saya)?|nama\s+saya|namaku|nama\s+lengkap\s+saya|i'm|i\s+am|my\s+name\s+is|saya\s+adalah|saya\s+bernama|aku\s+adalah|aku\s+bernama)\b`)

// headlineNoise reports a name taken from a page headline rather than stated
// by the person, such as "Noya Dzakwan R.'s Post".
var headlineNoiseWords = map[string]bool{
	"post": true, "posts": true, "profile": true, "profiles": true,
	"linkedin": true, "instagram": true, "facebook": true, "twitter": true,
	"page": true, "pages": true, "timeline": true, "photos": true,
	"videos": true, "cv": true, "resume": true, "about": true,
}

func headlineNoise(name string) bool {
	for _, token := range nameTokens(name) {
		if headlineNoiseWords[token] {
			return true
		}
	}
	return false
}

// statedName is the fullest name a candidate's own public page states in a
// self-introduction, or "" when the page does not state one. It reads every
// text-bearing evidence value, including body text a search snippet already
// exposed, so a login wall that cut the page short cannot hide the sentence
// that was read.
func statedName(c domain.Case, seed domain.Candidate) string {
	reference := c.Target.Name
	if c.Search != nil && c.Search.Name != "" {
		reference = c.Search.Name
	}
	if len(nameTokens(reference)) == 0 {
		return ""
	}
	best := ""
	for _, e := range c.Evidence {
		if e.CandidateID != seed.ID || e.Status != "OBSERVED" || e.SupersededBy != "" || len(e.Sources) == 0 {
			continue
		}
		switch e.Type {
		case "page_title", "page_description", "page_text", "search_title", "search_snippet", "name", "profile_display_name":
		default:
			continue
		}
		for _, loc := range selfIntroStatement.FindAllStringIndex(e.Value, -1) {
			phrase := namePhraseAfter(e.Value[loc[1]:])
			if phrase == "" || !completesName(phrase, reference) {
				continue
			}
			if len(nameTokens(phrase)) > len(nameTokens(best)) || len(nameTokens(phrase)) == len(nameTokens(best)) && len(phrase) > len(best) {
				best = phrase
			}
		}
	}
	return best
}

// namePhraseAfter reads the capitalized name that follows a self-introduction
// marker. It stops at a sentence mark, a possessive, a lowercase word, or a
// headline word, so "Perkenalkan saya Noya Dzakwan Rahman. Mahasiswa ..."
// yields "Noya Dzakwan Rahman" and not the following sentence.
func namePhraseAfter(text string) string {
	parts := []string{}
	for _, raw := range strings.Fields(text) {
		if len(parts) >= 6 {
			break
		}
		word := strings.TrimLeft(raw, `("'“”‘’,;:.-–—`)
		possessive := strings.HasSuffix(word, "'s") || strings.HasSuffix(word, "’s")
		if possessive {
			word = word[:len(word)-2]
		}
		word = strings.TrimRight(word, `.,;:!?)]"'“”‘’`)
		if word == "" {
			continue
		}
		first, _ := utf8.DecodeRuneInString(word)
		if !unicode.IsUpper(first) {
			break
		}
		if len(parts) > 0 && headlineNoiseWords[strings.ToLower(word)] {
			break
		}
		parts = append(parts, word)
		if possessive || strings.ContainsAny(raw, ".,;:!?") {
			break
		}
	}
	name := strings.Join(parts, " ")
	if len(parts) < 2 || !profile.DisplayName(name) {
		return ""
	}
	return name
}

// nameTokens lowercases a name for comparison and drops punctuation and the
// possessive "'s" a headline uses.
func nameTokens(raw string) []string {
	fields := strings.Fields(raw)
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSuffix(field, "'s")
		field = strings.TrimSuffix(field, "’s")
		field = strings.Trim(field, `.,;:!?'"()[]{}<>`)
		if field != "" {
			out = append(out, strings.ToLower(field))
		}
	}
	return out
}

// completesName reports whether name states the same person as basis with at
// least as much detail. A one-letter basis token may match the full word that
// begins with it, so "Noya Dzakwan R." grows into "Noya Dzakwan Rahman" but an
// unrelated headline does not.
func completesName(name, basis string) bool {
	n, b := nameTokens(name), nameTokens(basis)
	if len(n) < len(b) || len(b) == 0 {
		return false
	}
	fuller := len(n) > len(b)
	for i := range b {
		if n[i] == b[i] {
			continue
		}
		if len(b[i]) == 1 && strings.HasPrefix(n[i], b[i]) {
			fuller = true
			continue
		}
		return false
	}
	return fuller
}

// candidateRole returns the position a candidate's own page states, so a
// deeper search can pair the name with the employer and the role. The
// extraction summary is preferred; a role claim or relation covers pages whose
// summary only kept the employer.
func candidateRole(c domain.Case, seed domain.Candidate) string {
	informative := func(raw string) string {
		value, err := normalizeContextClue(raw)
		if err != nil || !evidence.Informative(value) {
			return ""
		}
		return value
	}
	if value := informative(seed.Role); value != "" {
		return value
	}
	for _, claim := range seed.RoleClaims {
		if value := informative(claim.Value); value != "" {
			return value
		}
	}
	for _, relation := range c.Relations {
		if relation.CandidateID != seed.ID || (relation.Kind != "employment" && relation.Kind != "education") {
			continue
		}
		if value := informative(relation.Role); value != "" {
			return value
		}
	}
	return ""
}

func deeperClues(c domain.Case) map[string]DeeperClues {
	out := map[string]DeeperClues{}
	owner := knownOwnerName(c)
	for _, seed := range c.Candidates {
		in, err := deeperInput(c, seed)
		if err != nil {
			continue
		}
		clue := DeeperClues{Name: in.Name, Company: in.Company, Location: in.Location, Site: in.Site, NameOrigin: "search"}
		candidate := candidateName(c, seed)
		if candidate != "" {
			clue.NameOrigin = "candidate"
		}
		// A confirmed profile whose own posts state a fuller name offers that
		// name, so the next Deep Search does not start again from the short
		// display name.
		if owner != "" && seed.Decision == "CONFIRM" && (clue.Name == "" || strings.EqualFold(owner, clue.Name) || completesName(owner, clue.Name)) {
			clue.Name, clue.NameOrigin = owner, "posts"
		}
		if len(in.Accounts) > 0 {
			clue.Username, clue.Platform = in.Accounts[0].Username, in.Accounts[0].Platform
		}
		out[seed.ID] = clue
	}
	return out
}

// knownOwnerName is the fullest name the subject stated in the posts of their
// confirmed profiles, or "" when no such name was read. A public page that
// introduces its owner by name counts as the owner's own statement even when
// the caption model did not read it.
func knownOwnerName(c domain.Case) string {
	subject := c.Target.Name
	if c.Search != nil && c.Search.Name != "" {
		subject = c.Search.Name
	}
	confirmed := map[string]bool{}
	for _, cand := range c.Candidates {
		confirmed[cand.ID] = cand.Decision == "CONFIRM"
	}
	var facts []domain.CaptionFact
	for _, f := range c.CaptionFacts {
		if confirmed[f.CandidateID] {
			facts = append(facts, f)
		}
	}
	best := captions.OwnerName(facts, subject)
	for _, cand := range c.Candidates {
		if cand.Decision != "CONFIRM" {
			continue
		}
		if stated := statedName(c, cand); len(nameTokens(stated)) > len(nameTokens(best)) {
			best = stated
		}
	}
	return best
}
