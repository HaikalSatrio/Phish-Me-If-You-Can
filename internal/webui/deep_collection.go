package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/search"
)

func mergeOrganizations(base []string, extra ...string) []string {
	out := append([]string(nil), base...)
	seen := map[string]bool{}
	for _, value := range out {
		seen[strings.ToLower(value)] = true
	}
	for _, value := range extra {
		value = strings.Join(strings.Fields(value), " ")
		if value == "" || seen[strings.ToLower(value)] {
			continue
		}
		if len(out) >= 4 {
			break
		}
		seen[strings.ToLower(value)] = true
		out = append(out, value)
	}
	return out
}

// addOrganization records one organization clue when there is room for it. The
// search runs one query per clue, so a repeated spelling would spend budget on
// a query nobody needs.
func addOrganization(list *[]string, seen map[string]bool, value string) {
	value = strings.Join(strings.Fields(value), " ")
	if value == "" || seen[strings.ToLower(value)] || len(*list) >= 4 {
		return
	}
	seen[strings.ToLower(value)] = true
	*list = append(*list, value)
}

// representedAffiliation reports whether the clues already spell out the
// company, such as "Bina Nusantara" for "binus". The company is always one of
// the search clues, so its own spelling does not need a second organization
// slot: the alias merge fills the fuller spelling when there is room.
func representedAffiliation(clues []string, company string) bool {
	if strings.TrimSpace(company) == "" {
		return false
	}
	for _, clue := range clues {
		if strings.EqualFold(strings.Join(strings.Fields(clue), " "), strings.Join(strings.Fields(company), " ")) {
			return true
		}
		if collector.AffiliationMatches(company, clue) {
			return true
		}
	}
	return false
}

// withUnitClue adds the role, department or program the operator typed to the
// organization clues. A company that pages spell out in several ways can fill
// all four slots with one institution, so in a full list the operator's own
// clue replaces a spelling of that company instead of failing the search.
func withUnitClue(base []string, unit, company string) ([]string, error) {
	if strings.TrimSpace(unit) == "" {
		return base, nil
	}
	for _, value := range base {
		if strings.EqualFold(strings.Join(strings.Fields(value), " "), strings.Join(strings.Fields(unit), " ")) {
			return base, nil
		}
	}
	if len(base) < 4 {
		return domain.NormalizeOrganizations(append(append([]string(nil), base...), unit))
	}
	// The bare company spelling is the cheapest to drop: the company clue is
	// already searched on its own.
	drop := -1
	for i := len(base) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.Join(strings.Fields(base[i]), " "), strings.Join(strings.Fields(company), " ")) {
			drop = i
			break
		}
	}
	for i := len(base) - 1; i >= 0 && drop < 0; i-- {
		if representedAffiliation(base[i:i+1], company) {
			drop = i
		}
	}
	if drop < 0 {
		return domain.NormalizeOrganizations(append(append([]string(nil), base...), unit))
	}
	orgs := append(append([]string(nil), base[:drop]...), base[drop+1:]...)
	return domain.NormalizeOrganizations(append(orgs, unit))
}

func collectionInput(c domain.Case, requested []string) (search.Input, []string, error) {
	in := search.Input{Provider: "web", DiscoverAccounts: true, Focused: true}
	if c.Search != nil {
		in.Company = c.Search.Company
		in.Location = c.Search.Location
	}
	ids, hosts := []string{}, map[string]bool{}
	known, names, urls, organizations := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, seed := range c.Candidates {
		if seed.Decision != "CONFIRM" {
			continue
		}
		part, err := deeperInput(c, seed)
		if err != nil {
			return in, nil, err
		}
		ids = append(ids, seed.ID)
		known[seed.ID] = true
		if !urls[part.URL] {
			urls[part.URL] = true
			in.URLs = append(in.URLs, part.URL)
			u, _ := url.Parse(part.URL)
			hosts[u.Hostname()] = true
		}
		if part.Name != "" && !names[strings.ToLower(part.Name)] {
			names[strings.ToLower(part.Name)] = true
			in.Names = append(in.Names, part.Name)
			if len(strings.Fields(part.Name)) > len(strings.Fields(in.Name)) {
				in.Name = part.Name
			}
		}
		in.Accounts = append(in.Accounts, part.Accounts...)
		if in.Company == "" {
			in.Company = part.Company
		}
		if in.Site == "" {
			in.Site = part.Site
		}
		if in.Location == "" {
			in.Location = part.Location
		}
		for _, org := range part.Organizations {
			addOrganization(&in.Organizations, organizations, org)
		}
		// The company is a search clue in its own right; a second slot for the
		// same spelling would cost a query.
		if !representedAffiliation(in.Organizations, part.Company) {
			addOrganization(&in.Organizations, organizations, part.Company)
		}
	}
	if len(ids) == 0 {
		return in, ids, fmt.Errorf("Save at least one candidate first.")
	}
	// The search keyword may be a short name. The company's own domains are
	// the most likely place to find a fuller name, so add one as a site hint.
	if in.Site == "" {
		if domains := collector.CompanySites(in.Company, 1); len(domains) > 0 {
			in.Site = domains[0]
		}
	}
	if in.Company != "" {
		in.Organizations = mergeOrganizations(in.Organizations, collector.CompanyAliases(in.Company)...)
	}
	emails := map[string]bool{}
	for _, e := range c.Evidence {
		if !known[e.CandidateID] || e.Status != "OBSERVED" || e.SupersededBy != "" || len(e.Sources) == 0 {
			continue
		}
		switch e.Type {
		case "name", "profile_display_name":
			if profile.DisplayName(e.Value) && !names[strings.ToLower(e.Value)] {
				names[strings.ToLower(e.Value)] = true
				in.Names = append(in.Names, e.Value)
			}
		case "email", "page_email":
			if email, err := domain.NormalizeEmailClue(e.Value); err == nil && email != "" && !emails[email] {
				emails[email] = true
				in.Emails = append(in.Emails, email)
			}
		case "page_account":
			if platform, username, ok := collector.AccountRoute(e.Value); ok {
				in.Accounts = append(in.Accounts, domain.AccountClue{Platform: platform, Username: username})
				if !urls[e.Value] && len(in.URLs) < 80 {
					urls[e.Value] = true
					in.URLs = append(in.URLs, e.Value)
				}
			}
		case "organization", "organization_label", "workplace":
			if value, err := normalizeContextClue(e.Value); err == nil && value != "" && !organizations[strings.ToLower(value)] && len(in.Organizations) < 4 {
				organizations[strings.ToLower(value)] = true
				in.Organizations = append(in.Organizations, value)
			}
		}
	}
	for _, id := range requested {
		if !known[id] {
			return in, ids, fmt.Errorf("Deep Search can only use saved candidates in this collection.")
		}
	}
	if c.Search != nil {
		latest := map[string]string{}
		for _, step := range c.Search.Research {
			if step.URL != "" {
				latest[step.URL] = step.Action
			}
		}
		for _, step := range c.Search.Research {
			if step.Action != "pending_page" || latest[step.URL] != "pending_page" || urls[step.URL] || len(in.URLs) >= 80 {
				continue
			}
			u, err := url.Parse(step.URL)
			if err == nil && hosts[u.Hostname()] {
				urls[step.URL] = true
				in.URLs = append(in.URLs, step.URL)
			}
		}
	}
	in.URL = in.URLs[0]
	accounts, seenAccounts := []domain.AccountClue{}, map[string]bool{}
	for _, account := range in.Accounts {
		normalized, err := collector.NormalizeAccounts([]domain.AccountClue{account})
		if err != nil {
			return in, ids, err
		}
		key := normalized[0].Platform + ":" + strings.ToLower(normalized[0].Username)
		if !seenAccounts[key] && len(accounts) < 8 {
			accounts = append(accounts, normalized[0])
			seenAccounts[key] = true
		}
	}
	in.Accounts = accounts
	return in, ids, nil
}

func (s *Server) deepenCollection(w http.ResponseWriter, input deepenRequest, c domain.Case, parent string) {
	if len(input.OtherInformation) > 2000 || strings.ContainsRune(input.OtherInformation, '\x00') {
		problem(w, 422, "Other information must fit within 2000 bytes.")
		return
	}
	in, ids, err := collectionInput(c, input.CandidateIDs)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	for _, clue := range []struct {
		value  *string
		target *string
	}{{input.Name, &in.Name}, {input.Company, &in.Company}, {input.Location, &in.Location}} {
		if clue.value != nil {
			*clue.target, err = normalizeContextClue(*clue.value)
			if err != nil {
				problem(w, 422, err.Error())
				return
			}
		}
	}
	if input.Unit != nil && strings.TrimSpace(*input.Unit) != "" {
		unit, err := normalizeContextClue(*input.Unit)
		if err != nil {
			problem(w, 422, err.Error())
			return
		}
		in.Organizations, err = withUnitClue(in.Organizations, unit, in.Company)
		if err != nil {
			problem(w, 422, err.Error())
			return
		}
	}
	if input.Site != nil {
		in.Site = strings.ToLower(strings.TrimSpace(*input.Site))
		if in.Site != "" && !collector.ValidSite(in.Site) {
			problem(w, 422, "Use a domain without a scheme or path.")
			return
		}
	}
	if accounts := instagramSeeds(c, ids); len(accounts) > 0 {
		in.InstagramPosts, in.InstagramAfter = s.deepPosts(), accounts
	}
	if socialSeeds(c, ids) > 0 {
		in.SocialPosts = s.deepPosts()
	}
	in.GitHubCommits = githubSeed(c, ids)
	audit := Audit{Action: "deepen", Parent: parent, Seeds: ids, Note: strings.TrimSpace(input.OtherInformation), Scope: fmt.Sprintf("Public relevant pages linked from %d saved candidates; respect robots, access controls, request limits and deadline", len(ids)), Authorization: input.Authorization, At: time.Now().UTC().Format(time.RFC3339)}
	s.launch(w, in, audit, &c)
}

// socialSeeds counts the confirmed social profiles among the seeds whose posts
// a Deep Search can read through a public API, or whose platform has none and
// is reported BLOCKED. Instagram is handled by its own long read.
func socialSeeds(c domain.Case, ids []string) int {
	seeds := map[string]bool{}
	for _, id := range ids {
		seeds[id] = true
	}
	count := 0
	for _, cand := range c.Candidates {
		if !seeds[cand.ID] || cand.Decision != "CONFIRM" {
			continue
		}
		platform, _, ok := collector.AccountRoute(cand.ProfileURL)
		if ok && socialPlatformName(platform) {
			count++
		}
	}
	return count
}

// githubSeed reports whether a confirmed GitHub account is among the seeds, so
// the Deep Search also reads the author emails of its own public commits.
func githubSeed(c domain.Case, ids []string) bool {
	seeds := map[string]bool{}
	for _, id := range ids {
		seeds[id] = true
	}
	for _, cand := range c.Candidates {
		if !seeds[cand.ID] || cand.Decision != "CONFIRM" {
			continue
		}
		if platform, _, ok := collector.AccountRoute(cand.ProfileURL); ok && platform == "github" {
			return true
		}
	}
	return false
}

// socialPlatformName reports whether a platform's posts the Social collector
// reads, either through a public API or by reporting it BLOCKED.
func socialPlatformName(platform string) bool {
	switch platform {
	case "bluesky", "reddit", "devto", "threads", "x", "facebook":
		return true
	}
	return false
}

// instagramSeeds returns the confirmed Instagram profiles among the seeds,
// each with the cursor where its last long read stopped, or "" to start
// from the newest post. A Deep Search reads their posts at length and
// continues an earlier read that ran out of pages.
func instagramSeeds(c domain.Case, ids []string) map[string]string {
	seeds := map[string]bool{}
	for _, id := range ids {
		seeds[id] = true
	}
	out := map[string]string{}
	for _, cand := range c.Candidates {
		platform, username, ok := profile.Account(cand.ProfileURL)
		if !seeds[cand.ID] || !ok || platform != "instagram" {
			continue
		}
		username = strings.ToLower(username)
		cursor, latest := "", ""
		for _, e := range c.Evidence {
			if e.CandidateID != cand.ID || e.Type != "instagram_collection" || e.SupersededBy != "" || len(e.Sources) == 0 {
				continue
			}
			var read struct {
				NextCursor string `json:"next_cursor"`
			}
			if json.Unmarshal([]byte(e.Value), &read) == nil && e.Sources[0].ObservedAt >= latest {
				latest, cursor = e.Sources[0].ObservedAt, read.NextCursor
			}
		}
		out[username] = cursor
	}
	return out
}
