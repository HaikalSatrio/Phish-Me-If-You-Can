package webui

import (
	"strings"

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
	if value, ok := profile.NameFromTitle(seed.ProfileURL, seed.Label); ok {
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
			if value, ok := profile.NameFromTitle(seed.ProfileURL, e.Value); ok {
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
		if len(strings.Fields(value)) > 1 {
			return value
		}
		if fallback == "" {
			fallback = value
		}
	}
	return fallback
}

func deeperClues(c domain.Case) map[string]DeeperClues {
	out := map[string]DeeperClues{}
	for _, seed := range c.Candidates {
		in, err := deeperInput(c, seed)
		if err != nil {
			continue
		}
		clue := DeeperClues{Name: in.Name, Company: in.Company, Location: in.Location, Site: in.Site, NameOrigin: "search"}
		if candidateName(c, seed) != "" {
			clue.NameOrigin = "candidate"
		}
		if len(in.Accounts) > 0 {
			clue.Username, clue.Platform = in.Accounts[0].Username, in.Accounts[0].Platform
		}
		out[seed.ID] = clue
	}
	return out
}
