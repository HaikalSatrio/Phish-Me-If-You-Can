package webui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
)

// MergeSummary says what a deeper search added to its parent snapshot.
type MergeSummary struct {
	NewCandidates int `json:"new_candidates"`
	NewEvidence   int `json:"new_evidence"`
}

// mergeDeeper adds the results of a deeper search to a copy of its parent
// snapshot. Parent candidates keep their decisions, evidence, and claims.
// Candidates that only the deeper search found are added as PENDING with
// everything derived from them. For candidates already in the parent, only
// new plain observations are added, so earlier claims stay valid. The merge is
// recorded as a new identity review, and the result must pass the same
// validation as any saved snapshot.
func mergeDeeper(parent, found domain.Case, parentID string, now time.Time) (domain.Case, MergeSummary, error) {
	var summary MergeSummary
	if parent.Search == nil || found.Search == nil {
		return parent, summary, fmt.Errorf("both snapshots must come from searches")
	}
	out := parent
	out.Candidates = append([]domain.Candidate(nil), parent.Candidates...)
	out.Evidence = append([]domain.Evidence(nil), parent.Evidence...)
	out.Relations = append([]domain.Relation(nil), parent.Relations...)
	out.NameClaims = append([]domain.NameClaim(nil), parent.NameClaims...)
	out.Extraction = append([]domain.ExtractionRun(nil), parent.Extraction...)
	out.Receipts = append([]domain.CollectionReceipt(nil), parent.Receipts...)
	out.Coverage = append([]domain.Coverage(nil), parent.Coverage...)
	out.IdentityReviews = append([]domain.IdentityReview(nil), parent.IdentityReviews...)

	known := map[string]bool{}
	for _, c := range parent.Candidates {
		known[c.ID] = true
	}
	added := map[string]bool{}
	for _, c := range found.Candidates {
		if known[c.ID] || added[c.ID] {
			continue
		}
		c.Decision = "PENDING"
		out.Candidates = append(out.Candidates, c)
		added[c.ID] = true
	}
	summary.NewCandidates = len(added)

	evidenceIDs := map[string]bool{}
	existing := map[string]bool{}
	for _, e := range out.Evidence {
		evidenceIDs[e.ID] = true
		for _, alias := range e.Aliases {
			evidenceIDs[alias] = true
		}
		existing[evidenceKey(e)] = true
	}
	for _, e := range found.Evidence {
		if added[e.CandidateID] {
			out.Evidence = append(out.Evidence, e)
			summary.NewEvidence++
			continue
		}
		// New observations about a parent candidate: plain facts only, since
		// derived records would have to agree with the parent's claims. Posts
		// from a long social read are new observations too; a post read again
		// is recognised by its address.
		social := socialEvidenceType(e.Type)
		if !known[e.CandidateID] || e.Status != "OBSERVED" || len(e.SupportingIDs) > 0 || e.SupersededBy != "" || social && !strings.HasSuffix(e.Type, "_post") && !strings.HasSuffix(e.Type, "_collection") {
			continue
		}
		key := evidenceKey(e)
		if existing[key] {
			continue
		}
		existing[key] = true
		base := e.ID
		for n := 1; evidenceIDs[e.ID]; n++ {
			e.ID = fmt.Sprintf("%s-deeper-%d", base, n)
		}
		e.Aliases = nil
		evidenceIDs[e.ID] = true
		out.Evidence = append(out.Evidence, e)
		summary.NewEvidence++
	}
	for _, r := range found.Relations {
		if added[r.CandidateID] {
			out.Relations = append(out.Relations, r)
		}
	}
	for _, n := range found.NameClaims {
		if added[n.CandidateID] {
			out.NameClaims = append(out.NameClaims, n)
		}
	}
	for _, run := range found.Extraction {
		if added[run.CandidateID] {
			out.Extraction = append(out.Extraction, run)
		}
	}

	receipts := map[string]int{}
	for i, r := range out.Receipts {
		receipts[r.URL] = i
	}
	for _, r := range found.Receipts {
		if r.Status == "SUCCESS" && !observedBy(out.Evidence, r) {
			continue
		}
		if i, exists := receipts[r.URL]; exists {
			if out.Receipts[i].Status != "SUCCESS" && r.Status == "SUCCESS" {
				out.Receipts[i] = r
			}
			continue
		}
		receipts[r.URL] = len(out.Receipts)
		out.Receipts = append(out.Receipts, r)
	}
	coverage := map[string]int{}
	for i, c := range out.Coverage {
		coverage[c.Source] = i
	}
	for _, c := range found.Coverage {
		if i, ok := coverage[c.Source]; ok {
			previous := out.Coverage[i].Status
			if c.Status == "SUCCESS" || (previous != "SUCCESS" && previous != "EMPTY" && c.Status != "NOT_CHECKED") {
				out.Coverage[i] = c
			}
			continue
		}
		coverage[c.Source] = len(out.Coverage)
		out.Coverage = append(out.Coverage, c)
	}

	session := *parent.Search
	session.Events = append(append([]domain.SearchEvent(nil), parent.Search.Events...), found.Search.Events...)
	session.Research = append(append([]domain.ResearchStep(nil), parent.Search.Research...), found.Search.Research...)
	session.Access = append(append([]domain.AccessEvent(nil), parent.Search.Access...), found.Search.Access...)
	session.RequestsUsed += found.Search.RequestsUsed
	session.Attempts += found.Search.Attempts
	session.UpdatedAt = found.Search.UpdatedAt
	accounts, err := collector.NormalizeAccounts(append(append([]domain.AccountClue(nil), parent.Search.Accounts...), found.Search.Accounts...))
	if err == nil {
		session.Accounts = accounts
	}
	if summary.NewCandidates > 0 {
		session.Status = "REVIEW_REQUIRED"
	}
	// Clues added for the deeper search become the case's context clues
	// when the parent search had none.
	if session.Company == "" {
		session.Company = found.Search.Company
	}
	if session.Location == "" {
		session.Location = found.Search.Location
	}
	session.Scope = strings.TrimSuffix(parent.Search.Scope, " Includes a deeper search from a confirmed candidate.") + " Includes a deeper search from a confirmed candidate."
	out.Search = &session

	// Earlier reviews listed every candidate of their time. The candidates
	// added here did not exist yet, so they are recorded as PENDING there.
	for i, review := range out.IdentityReviews {
		decisions := append([]domain.CandidateDecision(nil), review.Decisions...)
		for _, c := range out.Candidates {
			if added[c.ID] {
				decisions = append(decisions, domain.CandidateDecision{CandidateID: c.ID, Decision: "PENDING"})
			}
		}
		out.IdentityReviews[i].Decisions = decisions
	}
	if len(out.IdentityReviews) > 0 {
		at := now.UTC()
		if last, err := time.Parse(time.RFC3339, out.IdentityReviews[len(out.IdentityReviews)-1].At); err == nil && at.Before(last) {
			at = last
		}
		decisions := []domain.CandidateDecision{}
		for _, c := range out.Candidates {
			decisions = append(decisions, domain.CandidateDecision{CandidateID: c.ID, Decision: c.Decision})
		}
		out.IdentityReviews = append(out.IdentityReviews, domain.IdentityReview{At: at.Format(time.RFC3339), Reason: fmt.Sprintf("Deeper search results added to snapshot %s. Earlier decisions are kept; %d new candidates wait for review.", parentID, summary.NewCandidates), Decisions: decisions})
	}
	merged, err := evidence.Normalize(out)
	if err != nil {
		return parent, MergeSummary{}, fmt.Errorf("could not merge deeper results: %w", err)
	}
	return merged, summary, nil
}

func observedBy(items []domain.Evidence, r domain.CollectionReceipt) bool {
	for _, e := range items {
		if e.Status != "OBSERVED" {
			continue
		}
		for _, s := range e.Sources {
			if s.URL == r.URL && s.ResponseSHA256 == r.ResponseSHA256 && s.Rule == r.Rule {
				return true
			}
		}
	}
	return false
}

// evidenceKey is what two observations of one candidate share when they say
// the same thing. A social post is the same post at the same address, even
// when a later read adds its place or tagged accounts.
func evidenceKey(e domain.Evidence) string {
	value := strings.ToLower(strings.Join(strings.Fields(e.Value), " "))
	if socialEvidenceType(e.Type) && strings.HasSuffix(e.Type, "_post") {
		var post struct {
			URL string `json:"url"`
		}
		if json.Unmarshal([]byte(e.Value), &post) == nil && post.URL != "" {
			value = post.URL
		}
	}
	return e.CandidateID + "\x00" + e.Type + "\x00" + value
}

// socialEvidenceType reports whether an evidence type belongs to a social
// platform's post or collection, whose value must not be whitespace-folded.
func socialEvidenceType(t string) bool {
	for _, platform := range []string{"instagram", "bluesky", "reddit", "devto", "threads", "x", "facebook"} {
		if strings.HasPrefix(t, platform+"_") {
			return true
		}
	}
	return false
}
