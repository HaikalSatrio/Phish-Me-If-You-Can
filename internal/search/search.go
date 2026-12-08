package search

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/enrich"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/extract"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
)

type Config struct {
	Instagram             *collector.InstagramOptions `json:"instagram,omitempty"`
	Access                *collector.AccessOptions    `json:"access,omitempty"`
	Solver                *collector.SolverOptions    `json:"solver,omitempty"`
	Extraction            *extract.Config             `json:"extraction,omitempty"`
	SearXNGURL            string                      `json:"searxng_url,omitempty"`
	Version               string                      `json:"version"`
	CandidateLimit        int                         `json:"candidate_limit"`
	RequestBudget         int                         `json:"request_budget"`
	MaxAttempts           int                         `json:"max_attempts"`
	TimeoutSeconds        int                         `json:"timeout_seconds"`
	SessionTimeoutSeconds int                         `json:"session_timeout_seconds"`
	NameConfidence        float64                     `json:"name_confidence"`
	UsernameConfidence    float64                     `json:"username_confidence"`
	AttributeBoost        float64                     `json:"attribute_boost"`
	EvidenceConfidence    float64                     `json:"evidence_confidence"`
	Discoverability       float64                     `json:"discoverability"`
	SearXNGEngines        []string                    `json:"searxng_engines,omitempty"`
	SearchLanguage        string                      `json:"search_language,omitempty"`
	SearchTimeRange       string                      `json:"search_time_range,omitempty"`
	SearchPages           int                         `json:"search_pages,omitempty"`
	SearXNGSafeSearch     int                         `json:"searxng_safesearch,omitempty"`
}

func (c Config) SearXNGPreferences() collector.SearXNGOptions {
	return collector.SearXNGOptions{
		Language:   c.SearchLanguage,
		Engines:    c.SearXNGEngines,
		TimeRange:  c.SearchTimeRange,
		Pages:      c.SearchPages,
		SafeSearch: c.SearXNGSafeSearch,
	}
}

func (c Config) Validate() error {
	if c.Instagram != nil {
		if err := c.Instagram.Validate(); err != nil {
			return err
		}
	}
	if c.Access != nil {
		if err := c.Access.Validate(); err != nil {
			return err
		}
	}
	if c.Solver != nil {
		if err := c.Solver.Validate(); err != nil {
			return err
		}
	}
	if c.Extraction != nil {
		if err := c.Extraction.Validate(); err != nil {
			return err
		}
	}
	if c.Version == "" || c.CandidateLimit < 1 || c.CandidateLimit > 20 || c.RequestBudget < 1 || c.RequestBudget > 100 || c.MaxAttempts < 1 || c.MaxAttempts > 10 || c.TimeoutSeconds < 1 || c.TimeoutSeconds > 120 || c.SessionTimeoutSeconds < 1 || c.SessionTimeoutSeconds > 600 {
		return fmt.Errorf("invalid collector limits")
	}
	for _, v := range []float64{c.NameConfidence, c.UsernameConfidence, c.AttributeBoost, c.EvidenceConfidence, c.Discoverability} {
		if !evidence.Unit(v) {
			return fmt.Errorf("invalid collector confidence annotation")
		}
	}
	if err := c.SearXNGPreferences().Validate(); err != nil {
		return err
	}
	return nil
}

type Input struct {
	Email                                                      string
	Organizations                                              []string
	DiscoverAccounts                                           bool
	DiscoverAccountsSet                                        bool
	Name, Username, Company, Location, Provider, Platform, URL string
	Accounts                                                   []domain.AccountClue
	URLs                                                       []string
	Names                                                      []string
	Emails                                                     []string
	// Role is the position a confirmed candidate's page states. A Deep
	// Search uses it with the company so both the name alone and the
	// name-with-company-and-role pages are searched.
	Role string
	// Focused drops the bare-name query when context clues exist, so a search
	// that continues from a confirmed candidate stays on that person.
	Focused bool
	// Site optionally adds a "name site:domain" query, for example the
	// confirmed candidate's organization website.
	Site string
	// InstagramPosts, InstagramAfter and Topics pass a Deep Search's long
	// Instagram read and the details its posts revealed to the collector.
	InstagramPosts int
	InstagramAfter map[string]string
	// SocialPosts asks for a long read of a confirmed non-Instagram social
	// profile (Bluesky, Reddit, DEV) through its public API. Other platforms
	// with no login-free API are reported BLOCKED.
	SocialPosts int
	Topics      []string
	// GitHubCommits asks for the author emails of a confirmed GitHub
	// account's own public commits.
	GitHubCommits bool
}

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// profileText joins the public fields a collector observed, so an affiliation
// clue can match a page that states "Bina Nusantara University" for "Binus"
// even when the profile's company field is empty.
func profileText(p collector.Profile) string {
	values := []string{p.Name, p.Company, p.Location}
	for _, fact := range p.Facts {
		values = append(values, fact.Value)
	}
	return strings.Join(values, " ")
}

// observedName returns the person's name a page title states for an indexed
// profile, so a keyword search that did not yet fetch the page can still
// recognize the fuller name in the title.
func observedName(p collector.Profile) string {
	for _, fact := range p.Facts {
		if fact.Type == "search_title" || fact.Type == "page_title" {
			if name, ok := profile.NameFromTitle(p.URL, fact.Value); ok {
				return name
			}
		}
	}
	return ""
}

func Run(ctx context.Context, c collector.Collector, in Input, cfg Config, previous *domain.Case) (domain.Case, error) {
	if err := cfg.Validate(); err != nil {
		return domain.Case{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Username = strings.TrimPrefix(strings.TrimSpace(in.Username), "@")
	in.Role = strings.TrimSpace(in.Role)
	var clueErr error
	in.Email, clueErr = domain.NormalizeEmailClue(in.Email)
	if clueErr != nil {
		return domain.Case{}, clueErr
	}
	in.Organizations, clueErr = domain.NormalizeOrganizations(in.Organizations)
	if clueErr != nil {
		return domain.Case{}, clueErr
	}
	if len(in.Name) > 150 || len(in.Company) > 150 || len(in.Location) > 150 || len(in.Role) > 150 || len(in.Username) > 250 || len(in.URL) > 4096 {
		return domain.Case{}, fmt.Errorf("search clues must be at most 150 bytes")
	}
	in.Site = strings.ToLower(strings.TrimSpace(in.Site))
	if in.Site != "" && !collector.ValidSite(in.Site) {
		return domain.Case{}, fmt.Errorf("site must be a domain such as example.ac.id")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	configJSON, _ := json.Marshal(cfg)
	s := domain.SearchSession{StartedAt: now, Name: in.Name, Username: in.Username, Company: in.Company, Location: in.Location, Scope: "GitHub public profile scope only. Coverage is request completion, not coverage of the person's complete public footprint.", ConfigJSON: string(configJSON), Events: []domain.SearchEvent{}}
	s.Provider = in.Provider
	s.Email, s.Organizations, s.DiscoverAccounts = in.Email, in.Organizations, in.DiscoverAccounts
	if s.Provider == "" {
		s.Provider = "github"
		if len(in.Accounts) > 0 || in.Email != "" || len(in.Organizations) > 0 || in.DiscoverAccounts {
			s.Provider = "web"
		}
	}
	s.Platform = in.Platform
	s.URL = in.URL
	if previous != nil {
		if _, err := evidence.Normalize(*previous); err != nil {
			return domain.Case{}, fmt.Errorf("invalid saved session: %w", err)
		}
		if previous.Search == nil {
			return domain.Case{}, fmt.Errorf("input is not a saved search session")
		}
		s = *previous.Search
		if s.Provider == "" {
			s.Provider = "github"
		}
		if in.Provider != "" && in.Provider != s.Provider {
			return domain.Case{}, fmt.Errorf("start a new session to change provider")
		}
		if in.Platform != "" && in.Platform != s.Platform {
			return domain.Case{}, fmt.Errorf("start a new session to change platform")
		}
		if in.URL != "" && in.URL != s.URL {
			return domain.Case{}, fmt.Errorf("start a new session to change URL")
		}
		s.Events = append([]domain.SearchEvent(nil), s.Events...)
		if s.ConfigJSON != string(configJSON) {
			return domain.Case{}, fmt.Errorf("resume requires the original collector configuration")
		}
		if in.Name != "" && norm(in.Name) != norm(s.Name) {
			return domain.Case{}, fmt.Errorf("start a new session to change the subject name")
		}
		if in.Username != "" {
			s.Username = in.Username
		}
		if in.Company != "" {
			s.Company = in.Company
		}
		if in.Location != "" {
			s.Location = in.Location
		}
		if in.Email != "" {
			if s.Email != "" && !strings.EqualFold(s.Email, in.Email) {
				return domain.Case{}, fmt.Errorf("start a new session to change the email clue")
			}
			s.Email = in.Email
		}
		s.Organizations, clueErr = domain.NormalizeOrganizations(append(append([]string(nil), s.Organizations...), in.Organizations...))
		if clueErr != nil {
			return domain.Case{}, clueErr
		}
		if in.DiscoverAccountsSet {
			s.DiscoverAccounts = in.DiscoverAccounts
		} else {
			s.DiscoverAccounts = s.DiscoverAccounts || in.DiscoverAccounts
		}
	} else {
		var id [8]byte
		if _, err := rand.Read(id[:]); err != nil {
			return domain.Case{}, err
		}
		s.ID = "search-" + hex.EncodeToString(id[:])
	}
	accounts := append(append([]domain.AccountClue(nil), s.Accounts...), in.Accounts...)
	var accountErr error
	s.Accounts, accountErr = collector.NormalizeAccounts(accounts)
	if accountErr != nil {
		return domain.Case{}, accountErr
	}
	if len(s.Accounts) > 0 && (s.Provider != "web" || s.Platform != "" || s.Username != "") {
		return domain.Case{}, fmt.Errorf("-account requires -source web and cannot be combined with -username or -platform; scope each account as platform:username")
	}
	if s.Provider != "github" {
		s.Scope = "Public " + s.Provider + " observations only. Indexed snippets and page metadata are not verified personal facts. Coverage is request completion, not completeness across the internet."
	}
	if s.Email != "" || len(s.Organizations) > 0 {
		switch s.Provider {
		case "web", "searxng", "duckduckgo", "bing", "google", "brave", "google-api":
		default:
			return domain.Case{}, fmt.Errorf("email and organization clues require a search provider such as -source web")
		}
	}
	if s.DiscoverAccounts && s.Provider != "web" {
		return domain.Case{}, fmt.Errorf("-discover-accounts requires -source web")
	}
	if s.Name == "" && s.Username == "" && s.Email == "" && s.URL == "" && len(s.Accounts) == 0 {
		return domain.Case{}, fmt.Errorf("provide -name, -email, -username, -account, or -url; an organization alone does not identify a person")
	}
	if s.Provider == "github" && s.Username != "" && !collector.ValidLogin(s.Username) {
		return domain.Case{}, fmt.Errorf("invalid GitHub username")
	}
	if s.Attempts < 0 || s.RequestsUsed < 0 || s.Attempts >= cfg.MaxAttempts || s.RequestsUsed >= cfg.RequestBudget {
		return domain.Case{}, fmt.Errorf("session attempt or request budget exhausted")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.SessionTimeoutSeconds)*time.Second)
	defer cancel()
	ctx = collector.WithAccess(ctx, cfg.Access, cfg.RequestBudget-s.RequestsUsed)
	// Attach the challenge solver and its persistent cookie jar so a CAPTCHA
	// or Cloudflare interstitial is cleared in a real browser once, and the
	// clearance is reused by later plain-HTTP requests.
	var solverOpts *collector.SolverOptions
	if cfg.Solver != nil {
		solverOpts = cfg.Solver
	}
	if solverOpts != nil && solverOpts.Enabled() {
		var jar *collector.ClearanceJar
		stateDir := "data/access-state"
		if cfg.Access != nil && cfg.Access.StateDir != "" {
			stateDir = cfg.Access.StateDir
		}
		jar = collector.NewClearanceJar(stateDir)
		ctx = collector.WithSolver(ctx, solverOpts, jar)
	}
	r := c.Collect(ctx, collector.Query{Name: s.Name, Names: in.Names, Emails: in.Emails, URLs: in.URLs, Username: s.Username, Email: s.Email, Organizations: s.Organizations, DiscoverAccounts: s.DiscoverAccounts, Accounts: s.Accounts, Company: s.Company, Location: s.Location, Role: in.Role, URL: s.URL, Platform: s.Platform, Focused: in.Focused, Site: in.Site, InstagramPosts: in.InstagramPosts, InstagramAfter: in.InstagramAfter, SocialPosts: in.SocialPosts, GitHubCommits: in.GitHubCommits, Topics: in.Topics, Limit: cfg.CandidateLimit, Budget: cfg.RequestBudget - s.RequestsUsed})
	if requests, access, enabled := collector.AccessSnapshot(ctx); enabled {
		// Browser subprocesses have their own accounting; ordinary HTTP collectors use this transport.
		if s.Provider != "google" {
			r.Requests = requests
		}
		s.Access = append(append([]domain.AccessEvent(nil), s.Access...), access...)
	} else {
		// Instagram enables a host gate even when older configs omit access.
		s.Access = append(append([]domain.AccessEvent(nil), s.Access...), r.Access...)
	}
	now = time.Now().UTC().Format(time.RFC3339)
	s.Attempts++
	s.RequestsUsed += r.Requests
	s.Research = append(append([]domain.ResearchStep(nil), s.Research...), r.Research...)
	s.UpdatedAt = now
	s.Status = r.Status
	if len(r.Profiles) > 0 {
		s.Status = "REVIEW_REQUIRED"
	}
	if r.Incomplete && (len(r.Profiles) > 0 || r.Status == "SUCCESS" || r.Status == "EMPTY") {
		s.Status = "PARTIAL"
	}
	for _, event := range r.Events {
		s.Events = append(s.Events, domain.SearchEvent{At: now, Operation: event.Operation, Status: event.Status, Detail: event.Detail})
	}
	name := s.Name
	if name == "" {
		name = s.Username
	}
	if name == "" {
		name = s.Email
	}
	if name == "" {
		name = s.URL
	}
	if name == "" && len(s.Accounts) > 0 {
		name = s.Accounts[0].Platform + ":" + s.Accounts[0].Username
	}
	project := domain.Case{SchemaVersion: "1", Target: domain.Target{ID: s.ID, Name: name}, Search: &s, Candidates: []domain.Candidate{}, Evidence: []domain.Evidence{}, Coverage: []domain.Coverage{}}
	project.Receipts = r.Receipts
	coverageIndex := map[string]int{}
	for _, ev := range r.Events {
		// Follow-up research is reported in s.Research; coverage describes the
		// declared sources' primary collection.
		if strings.HasPrefix(ev.Operation, collector.ResearchPrefix) {
			continue
		}
		if index, ok := coverageIndex[ev.Operation]; ok {
			project.Coverage[index].Status = mergeCoverageStatus(project.Coverage[index].Status, ev.Status)
			continue
		}
		coverageIndex[ev.Operation] = len(project.Coverage)
		project.Coverage = append(project.Coverage, domain.Coverage{Source: ev.Operation, Status: ev.Status})
	}
	if r.Incomplete {
		project.Coverage = append(project.Coverage, domain.Coverage{Source: s.Provider + ":remaining-results", Status: "NOT_CHECKED"})
	}
	for _, p := range r.Profiles {
		id := fmt.Sprintf("github-%d", p.ID)
		profileURL := "https://github.com/" + p.Login
		sourceURL := "https://api.github.com/users/" + p.Login
		collectorName := "github-public-profile"
		if p.Key != "" {
			id = p.Key
			profileURL = p.URL
			sourceURL = p.SourceURL
			collectorName = s.Provider
		}
		candidate := domain.Candidate{ID: id, RequiresReview: true, Username: p.Login, DisplayName: p.Name, Company: p.Company, Location: p.Location, ProfileURL: "https://github.com/" + p.Login, Decision: "PENDING", Matches: []string{}, Contradictions: []string{}, Missing: []string{}}
		candidate.ProfileURL = profileURL
		candidate.DiscoveryBasis, candidate.LinkedFrom = p.DiscoveryBasis, p.LinkedFrom
		for _, linked := range collector.LinkedAccounts(p, s.Accounts) {
			candidate.Matches = append(candidate.Matches, fmt.Sprintf("Public page links to supplied %s:%s (evidence=%s-page_links); ownership unverified", linked.Platform, linked.Username, id))
		}
		for _, f := range p.Facts {
			if f.Type == "search_title" || f.Type == "page_title" {
				candidate.Label = f.Value
				break
			}
		}
		if s.Name != "" && norm(s.Name) == norm(p.Name) {
			candidate.Confidence = cfg.NameConfidence
			candidate.Matches = append(candidate.Matches, "Exact normalized public display name")
		} else if s.Name != "" && s.Company != "" && (collector.ExpandsName(s.Name, p.Name) || collector.ExpandsName(s.Name, observedName(p))) {
			// A short keyword such as a given name is expected to turn up the
			// person's fuller public name; that is the discovery the search
			// exists for, not a mismatch.
			candidate.Confidence += cfg.NameConfidence / 2
			candidate.Matches = append(candidate.Matches, "Public display name extends the supplied keyword")
		} else if s.Name != "" {
			candidate.Missing = append(candidate.Missing, "Exact display name match")
		}
		if s.Username != "" && strings.EqualFold(s.Username, p.Login) {
			candidate.Confidence = cfg.UsernameConfidence
			candidate.Matches = append(candidate.Matches, "Exact supplied username")
		}
		for _, a := range []struct{ kind, want, got string }{{"company", s.Company, p.Company}, {"location", s.Location, p.Location}} {
			if a.want == "" {
				candidate.Missing = append(candidate.Missing, "No operator "+a.kind+" clue")
				continue
			}
			// An affiliation clue can be satisfied by page text or education
			// claims even when the collector's workplace field is empty, so the
			// company check runs before the empty-field shortcut.
			if a.kind == "company" && (collector.AffiliationMatches(a.want, a.got) || collector.AffiliationMatches(a.want, profileText(p))) {
				candidate.Confidence += cfg.AttributeBoost
				candidate.Matches = append(candidate.Matches, "Public affiliation matches the supplied company")
				continue
			}
			if strings.TrimSpace(a.got) == "" {
				candidate.Missing = append(candidate.Missing, "Profile has no public "+a.kind)
				continue
			}
			if norm(a.want) == norm(a.got) {
				candidate.Confidence += cfg.AttributeBoost
				candidate.Matches = append(candidate.Matches, "Exact normalized "+a.kind)
			} else {
				candidate.Contradictions = append(candidate.Contradictions, "Supplied "+a.kind+" differs from public profile")
			}
		}
		if candidate.Confidence > 1 {
			candidate.Confidence = 1
		}
		facts := []collector.Fact{{Type: "username", Value: p.Login}, {Type: "name", Value: p.Name}, {Type: "workplace", Value: p.Company}, {Type: "location", Value: p.Location}, {Type: "email", Value: p.Email}, {Type: "website", Value: p.Blog}}
		facts = append(facts, p.Facts...)
		factCounts := map[string]int{}
		for _, fact := range facts {
			if !evidence.Informative(fact.Value) {
				continue
			}
			evidenceID := id + "-" + fact.Type
			factCounts[fact.Type]++
			if factCounts[fact.Type] > 1 {
				evidenceID += fmt.Sprintf("-%d", factCounts[fact.Type])
			}
			provenance := domain.Source{URL: sourceURL, ObservedAt: now, Collector: collectorName + "/" + cfg.Version, ResponseSHA256: p.ResponseSHA256, Rule: p.Rule}
			if source := collector.SourceForFact(p, fact); source.URL != "" {
				provenance.URL, provenance.ResponseSHA256, provenance.Rule = source.URL, source.ResponseSHA256, source.Rule
				provenance.RequestURL = source.RequestURL
				if source.ObservedAt != "" {
					provenance.ObservedAt = source.ObservedAt
				}
			}
			project.Evidence = append(project.Evidence, domain.Evidence{ID: evidenceID, CandidateID: id, Type: fact.Type, Value: fact.Value, Status: "OBSERVED", Confidence: cfg.EvidenceConfidence, Discoverability: cfg.Discoverability, Sources: []domain.Source{provenance}})
		}
		project.Candidates = append(project.Candidates, candidate)
	}
	extraction := extract.Config{}
	if cfg.Extraction != nil {
		extraction = *cfg.Extraction
	}
	return enrich.Run(ctx, project, extraction)
}

func mergeCoverageStatus(current, next string) string {
	rank := func(status string) int {
		switch status {
		case "BLOCKED":
			return 4
		case "FAILED":
			return 3
		case "NOT_CHECKED":
			return 2
		case "SUCCESS":
			return 1
		case "EMPTY":
			return 0
		default:
			return -1
		}
	}
	if rank(next) < 0 {
		return next
	}
	if rank(current) < 0 {
		return current
	}
	if rank(next) > rank(current) {
		return next
	}
	return current
}
