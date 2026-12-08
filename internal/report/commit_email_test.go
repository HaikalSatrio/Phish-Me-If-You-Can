package report

import (
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

const commitURL = "https://github.com/mira-example/orbit-notes/commit/a1"

func commitEmailCase(sources ...domain.Source) (domain.Case, domain.Report) {
	c := domain.Case{SchemaVersion: "1", Target: domain.Target{ID: "t", Name: "Mira Example"},
		Candidates: []domain.Candidate{{ID: "gh", Label: "mira-example", ProfileURL: "https://github.com/mira-example", Decision: "CONFIRM"}},
		Evidence:   []domain.Evidence{{ID: "gh-email", CandidateID: "gh", Type: "email", Value: "mira@orbit.example", Status: "OBSERVED", Sources: sources}},
	}
	pes := 40.0
	r := domain.Report{
		PES:            &pes,
		IdentityStates: map[string]string{"gh": "ACCEPTED"},
		Attributions: &domain.Attributions{Facts: []domain.Attribution{
			{Category: "email", Value: "mira@orbit.example", CandidateID: "gh", Shapley: 25},
			{Category: "username", Value: "mira-example", CandidateID: "gh", Shapley: 15},
		}},
	}
	return c, r
}

func TestCommitEmailGetsItsOwnFix(t *testing.T) {
	commit := domain.Source{URL: commitURL, Rule: commitEmailRule}
	c, r := commitEmailCase(commit)
	b := Brief(c, r, 0)
	if len(b.Steps) != 1 {
		t.Fatalf("one step expected: %+v", b.Steps)
	}
	s := b.Steps[0]
	if !strings.Contains(s.Text, "(mira@orbit.example) is written into your public Git commits") || !strings.Contains(s.Text, "Keep my email addresses private") || !strings.Contains(s.Reason, "Old commits keep") {
		t.Errorf("commit step text: %q / %q", s.Text, s.Reason)
	}
	if len(s.Places) != 1 || s.Places[0].URL != commitURL || s.Places[0].Name != "GitHub commit" {
		t.Errorf("commit step places: %+v", s.Places)
	}
	if f := emailFinding(b); f.Where != "Found in your public GitHub commits." {
		t.Errorf("commit-only finding: %q", f.Where)
	}

	// The same address also shown on the profile keeps the usual step too.
	c, r = commitEmailCase(commit, domain.Source{URL: "https://github.com/mira-example", Rule: "github-html-v4"})
	b = Brief(c, r, 0)
	if len(b.Steps) != 2 || !strings.HasPrefix(b.Steps[0].Text, "Remove your email address from 1 page") || !strings.Contains(b.Steps[1].Text, "Git commits") {
		t.Errorf("profile and commit: %+v", b.Steps)
	}
	if f := emailFinding(b); f.Where != "Found on your GitHub profile and in your public GitHub commits." {
		t.Errorf("profile and commit finding: %q", f.Where)
	}

	// An address only on a page gets only the usual step.
	c, r = commitEmailCase(domain.Source{URL: "https://github.com/mira-example", Rule: "github-html-v4"})
	b = Brief(c, r, 0)
	if len(b.Steps) != 1 || strings.Contains(b.Steps[0].Text, "Git commits") {
		t.Errorf("page only: %+v", b.Steps)
	}
	if f := emailFinding(b); f.Where != "Found on your GitHub profile." {
		t.Errorf("page-only finding: %q", f.Where)
	}

	// The minimum-removal plan names the commit fix too.
	c, r = commitEmailCase(commit)
	r.Remediation = &domain.Remediation{Threshold: 0.5, PESBefore: 40, Options: []domain.RemediationOption{{
		Categories: []string{"email"}, PESAfter: 15,
		Actions: []domain.RemediationStep{{Category: "email", Value: "mira@orbit.example", CandidateID: "gh"}},
	}}}
	b = Brief(c, r, 0)
	if len(b.Steps) != 1 || !strings.Contains(b.Steps[0].Text, "Git commits") {
		t.Errorf("remediation plan: %+v", b.Steps)
	}

	// The unscored briefing of an incomplete search does the same.
	c, r = commitEmailCase(commit)
	r.PES, r.Coverage, r.MinimumCoverage = nil, 0.4, 0.75
	b = Brief(c, r, 0)
	if len(b.Steps) != 1 || !strings.Contains(b.Steps[0].Text, "Git commits") {
		t.Errorf("unscored: %+v", b.Steps)
	}
	if f := emailFinding(b); f.Where != "Found in your public GitHub commits." {
		t.Errorf("unscored finding: %q", f.Where)
	}
}

func emailFinding(b Briefing) Finding {
	for _, f := range b.Findings {
		if f.Kind == "email" {
			return f
		}
	}
	return Finding{}
}
