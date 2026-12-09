package scoring

import (
	"math"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func policy10(t *testing.T) domain.Policy {
	t.Helper()
	var p domain.Policy
	if err := storage.Read("../../configs/pes-1.0-draft.json", &p); err != nil {
		t.Fatal(err)
	}
	if err := Validate(p); err != nil {
		t.Fatal(err)
	}
	return p
}

// account is a confirmed candidate at url.
func account(id, url string) domain.Candidate {
	return domain.Candidate{ID: id, ProfileURL: url, Decision: "CONFIRM", Confidence: 0.95, Matches: []string{"fixture"}}
}

func fact(id, candidate, typ, value string) domain.Evidence {
	return domain.Evidence{ID: id, CandidateID: candidate, Type: typ, Value: value, Status: "OBSERVED", Confidence: 0.95, Discoverability: 0.6,
		Sources: []domain.Source{{URL: "https://example.org/" + id, ObservedAt: "2026-11-01T00:00:00Z", Collector: "fixture"}}}
}

func case10(candidates []domain.Candidate, evidence ...domain.Evidence) domain.Case {
	return domain.Case{SchemaVersion: "1", Target: domain.Target{ID: "kevin", Name: "Kevin Example"}, Candidates: candidates, Evidence: evidence,
		Coverage: []domain.Coverage{{Source: "fixture", Status: "SUCCESS"}}}
}

func score(t *testing.T, c domain.Case, p domain.Policy) domain.Report {
	t.Helper()
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.PES == nil {
		t.Fatalf("no score: status %s", r.Status)
	}
	return r
}

func TestQuickReferenceVectorsScoreAsTheDraftStates(t *testing.T) {
	for _, tc := range []struct {
		vector   string
		score    float64
		severity string
	}{
		{"CC:N/IL:S/PC:L/AL:N/SR:N", 2.2, "Low"},
		{"CC:P/IL:M/PC:L/AL:O/SR:N", 5.4, "Medium"},
		{"CC:P/IL:S/PC:H/AL:O/SR:P", 6.9, "Medium"},
		{"CC:P/IL:M/PC:H/AL:R/SR:P", 8.4, "High"},
		{"CC:D/IL:M/PC:H/AL:O/SR:P", 8.7, "High"},
		{"CC:D/IL:M/PC:H/AL:R/SR:C", 9.8, "Critical"},
		{"CC:D/IL:S/PC:N/AL:N/SR:N", 0.0, "None"},
	} {
		v := vector10{}
		for _, part := range strings.Split(tc.vector, "/") {
			m, code, _ := strings.Cut(part, ":")
			v[m] = code
		}
		if got := v.score(); got != tc.score || Severity10(got) != tc.severity {
			t.Errorf("%s = %.1f %s, want %.1f %s", tc.vector, got, Severity10(got), tc.score, tc.severity)
		}
		if v.String() != "PES:1.0-draft/"+tc.vector {
			t.Errorf("vector string %q", v.String())
		}
	}
}

func TestRoundupIsTheCVSSCeiling(t *testing.T) {
	for in, want := range map[float64]float64{4.02: 4.1, 4.0: 4.0, 4.0000000001: 4.0, 6.897: 6.9, 0.01: 0.1, 10: 10} {
		if got := roundup(in); got != want {
			t.Errorf("roundup(%v) = %v, want %v", in, got, want)
		}
	}
}

// Draft example 8.1: one Instagram account whose bio names a campus, a hobby
// and an event, with no email or phone.
func TestOneInstagramAccountWithARichBio(t *testing.T) {
	p := policy10(t)
	r := score(t, case10([]domain.Candidate{account("ig", "https://www.instagram.com/kevin.example/")},
		fact("campus", "ig", "education", "Binus University"),
		fact("hobby", "ig", "hobby", "CTF"),
		fact("event", "ig", "public_event", "Cyber Jawara 2026"),
	), p)
	if r.Vector != "PES:1.0-draft/CC:P/IL:S/PC:H/AL:O/SR:P" || *r.PES != 6.9 || r.Severity != "Medium" {
		t.Fatalf("got %s %.1f %s", r.Vector, *r.PES, r.Severity)
	}
	if got := r.Metrics["CC"].CandidateIDs; len(got) != 1 || got[0] != "ig" {
		t.Fatalf("CC accounts %v", got)
	}
}

// Draft example 8.2: LinkedIn plus a second site, a named teammate, no email.
func TestStudentOnTwoSitesWithANamedTeammate(t *testing.T) {
	p := policy10(t)
	r := score(t, case10([]domain.Candidate{
		account("li", "https://www.linkedin.com/in/kevin-example"),
		account("gh", "https://github.com/kevinexample"),
	},
		fact("campus", "li", "education", "Binus University"),
		fact("role", "li", "role", "Club treasurer"),
		fact("hobby", "gh", "hobby", "CTF"),
		fact("event", "li", "public_event", "Cyber Jawara 2026"),
		fact("mate", "li", "professional_relationship", "Teammate Rina"),
	), p)
	if r.Vector != "PES:1.0-draft/CC:P/IL:M/PC:H/AL:R/SR:P" || *r.PES != 8.4 || r.Severity != "High" {
		t.Fatalf("got %s %.1f %s", r.Vector, *r.PES, r.Severity)
	}
}

func TestContactWithoutStoryMaterialScoresNone(t *testing.T) {
	p := policy10(t)
	r := score(t, case10([]domain.Candidate{account("gh", "https://github.com/kevinexample")}, fact("mail", "gh", "email", "kevin@example.org")), p)
	if *r.PES != 0 || r.Severity != "None" || r.Metrics["CC"].Code != "D" {
		t.Fatalf("got %.1f %s %s", *r.PES, r.Severity, r.Vector)
	}
}

func TestGenericMailboxIsNotADirectRoute(t *testing.T) {
	p := policy10(t)
	c := case10([]domain.Candidate{account("gh", "https://github.com/kevinexample")},
		fact("mail", "gh", "email", "info@example.org"), fact("hobby", "gh", "hobby", "CTF"))
	if r := score(t, c, p); r.Metrics["CC"].Code != "N" {
		t.Fatalf("info@ gave CC:%s", r.Metrics["CC"].Code)
	}
	c.Evidence[0].Value = "kevin@example.org"
	if r := score(t, c, p); r.Metrics["CC"].Code != "D" {
		t.Fatalf("personal email gave CC:%s", r.Metrics["CC"].Code)
	}
}

func TestPersonalRelationshipCanBeImpersonated(t *testing.T) {
	p := policy10(t)
	r := score(t, case10([]domain.Candidate{account("ig", "https://www.instagram.com/kevin.example/")},
		fact("sister", "ig", "personal_relationship", "@rina.example (sister)")), p)
	if r.Metrics["AL"].Code != "R" || r.Metrics["PC"].Code != "L" {
		t.Fatalf("got %s", r.Vector)
	}
}

// Linkage counts the subject's own accounts, not pages that mention them.
func TestLinkageIgnoresThirdPartyPages(t *testing.T) {
	p := policy10(t)
	r := score(t, case10([]domain.Candidate{
		account("ig", "https://www.instagram.com/kevin.example/"),
		account("post", "https://www.facebook.com/groups/1/posts/2/"),
		account("news", "https://example-campus.ac.id/berita/juara-ctf"),
	}, fact("hobby", "ig", "hobby", "CTF")), p)
	if r.Metrics["IL"].Code != "S" {
		t.Fatalf("third-party pages raised linkage: %s", r.Vector)
	}
	r = score(t, case10([]domain.Candidate{
		account("ig", "https://www.instagram.com/kevin.example/"),
		account("bsky", "https://bsky.app/profile/kevin.example.com"),
	}, fact("hobby", "ig", "hobby", "CTF")), p)
	if r.Metrics["IL"].Code != "M" {
		t.Fatalf("two own accounts on two sites: %s", r.Vector)
	}
}

func TestAttributionsAndRemediationMatchPES10(t *testing.T) {
	p := policy10(t)
	c := case10([]domain.Candidate{
		account("li", "https://www.linkedin.com/in/kevin-example"),
		account("ig", "https://www.instagram.com/kevin.example/"),
	},
		fact("work", "li", "workplace", "Example Company"),
		fact("mate", "li", "professional_relationship", "Colleague Rina"),
		fact("event", "ig", "public_event", "Example conference 2026"),
		fact("mail", "li", "email", "kevin@example.org"),
		fact("hobby", "ig", "hobby", "Running"),
	)
	r := score(t, c, p)
	a := r.Attributions
	if a == nil || math.Abs(a.Total-*r.PES) > 1e-9 {
		t.Fatalf("attribution total %+v, PES %.1f", a, *r.PES)
	}
	for _, list := range [][]domain.Attribution{a.Facts, a.Accounts} {
		sum := 0.0
		for _, x := range list {
			sum += x.Shapley
			if x.Shapley < -1e-9 {
				t.Errorf("negative Shapley under a monotone score: %+v", x)
			}
		}
		if math.Abs(sum-a.Total) > 0.001 {
			t.Errorf("attributions sum %.4f, total %.4f", sum, a.Total)
		}
	}
	m := r.Remediation
	if m == nil || m.PESBefore != *r.PES || len(m.Options) == 0 {
		t.Fatalf("remediation %+v", m)
	}
	for _, o := range m.Options {
		if o.PESAfter > m.PESBefore || !strings.HasPrefix(o.VectorAfter, "PES:1.0-draft/") {
			t.Errorf("option %+v", o)
		}
		for _, step := range o.Actions {
			if step.Category == accountCategory {
				t.Errorf("remediation hides an account: %+v", step)
			}
		}
	}
}

func TestPES10PolicyRejectsWeights(t *testing.T) {
	p := policy10(t)
	p.Weights = map[string]float64{"discoverability": 1}
	if Validate(p) == nil {
		t.Fatal("weights accepted under PES 1.0")
	}
	p.Weights, p.Formula = nil, "pes-9"
	if Validate(p) == nil {
		t.Fatal("unknown formula accepted")
	}
}
