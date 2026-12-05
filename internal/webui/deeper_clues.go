package webui

import (
	"strings"
	"unicode"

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
	return fallback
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
		if owner != "" && seed.Decision == "CONFIRM" && (clue.Name == "" || strings.EqualFold(owner, clue.Name) || captions.ExtendsName(owner, clue.Name)) {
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
// confirmed profiles, or "" when no such name was read.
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
	return captions.OwnerName(facts, subject)
}
