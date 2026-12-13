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
	// The Instagram DM is the channel, so the campus and event scenarios are
	// complete without an email.
	if r.Vector != "PES:1.0-draft/CC:P/IL:S/PC:H/AL:O/SR:C" || *r.PES != 7.7 || r.Severity != "High" {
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
	if r.Vector != "PES:1.0-draft/CC:P/IL:M/PC:H/AL:R/SR:C" || *r.PES != 8.8 || r.Severity != "High" {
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

// A job history or a second role on one profile still shows that a workplace
// and a role are public; it must not set both aside and lower the score.
func TestSecondWorkplaceOrRoleNeverLowersPES10(t *testing.T) {
	p := policy10(t)
	li := account("li", "https://www.linkedin.com/in/kevin-example")
	base := []domain.Evidence{fact("work", "li", "workplace", "Orbit University"), fact("role", "li", "role", "Lab assistant"), fact("mail", "li", "email", "kevin@example.org")}
	before := *score(t, case10([]domain.Candidate{li}, base...), p).PES
	for _, extra := range []domain.Evidence{fact("work-old", "li", "workplace", "Example Corp"), fact("role-2", "li", "role", "Club treasurer")} {
		r := score(t, case10([]domain.Candidate{li}, append(append([]domain.Evidence(nil), base...), extra)...), p)
		if *r.PES < before {
			t.Errorf("adding %s %q lowered PES %.1f -> %.1f (%s)", extra.Type, extra.Value, before, *r.PES, r.Vector)
		}
		if !strings.Contains(strings.Join(r.Limitations, " "), "more than one value on one account") {
			t.Errorf("divergent %s not flagged for review: %v", extra.Type, r.Limitations)
		}
	}
	// Only the conflicting values: still scored, not withheld.
	r := score(t, case10([]domain.Candidate{li}, fact("w1", "li", "workplace", "Orbit University"), fact("w2", "li", "workplace", "Example Corp")), p)
	if r.Metrics["AL"].Code != "O" {
		t.Errorf("two workplaces gave %s", r.Vector)
	}
}

// A source that did not complete can only have hidden facts, so the score is
// kept as a lower bound instead of being withdrawn.
func TestFailedSourceKeepsALowerBoundScore(t *testing.T) {
	p := policy10(t)
	c := case10([]domain.Candidate{account("ig", "https://www.instagram.com/kevin.example/")}, fact("hobby", "ig", "hobby", "CTF"), fact("mail", "ig", "email", "kevin@example.org"))
	before := *score(t, c, p).PES
	c.Coverage = append(c.Coverage, domain.Coverage{Source: "github", Status: "FAILED"})
	r := score(t, c, p)
	if *r.PES != before || r.Coverage >= p.MinimumCoverage {
		t.Fatalf("PES %.1f -> %.1f at coverage %.2f", before, *r.PES, r.Coverage)
	}
	if !strings.Contains(strings.Join(r.Limitations, " "), "lower bound") {
		t.Errorf("partial score not called a lower bound: %v", r.Limitations)
	}
}

// The DM that sets CC:P also carries a scenario's message; a site without
// direct messages does not. Hiding the email cannot close a scenario the DM
// still carries, because the channel is a gate and the story facts decide.
func TestDirectMessagesMeetTheScenarioChannel(t *testing.T) {
	p := policy10(t)
	support := func(r domain.Report, id string) domain.Scenario {
		for _, s := range r.Scenarios {
			if s.ID == id {
				return s
			}
		}
		t.Fatalf("no scenario %s", id)
		return domain.Scenario{}
	}
	ig := score(t, case10([]domain.Candidate{account("ig", "https://www.instagram.com/kevin.example/")},
		fact("hobby", "ig", "hobby", "CTF"), fact("event", "ig", "public_event", "Orbit CTF 2026")), p)
	if s := support(ig, "community_event"); s.Support != 1 || !strings.Contains(strings.Join(s.Met, ","), DirectMessageCategory) {
		t.Fatalf("DM did not meet the channel: %+v", s)
	}
	if ig.Metrics["SR"].Code != "C" {
		t.Errorf("report scenarios and SR disagree: %s", ig.Vector)
	}
	gh := score(t, case10([]domain.Candidate{account("gh", "https://github.com/kevinexample")},
		fact("hobby", "gh", "hobby", "CTF"), fact("event", "gh", "public_event", "Orbit CTF 2026")), p)
	if s := support(gh, "community_event"); s.Support != 0 || strings.Contains(strings.Join(s.Met, ","), DirectMessageCategory) {
		t.Fatalf("a site without messages opened the channel: %+v", s)
	}
	// A reachable person whose story facts are only partly public is not a
	// complete scene, and hiding the email cannot close a scenario the DM
	// still carries.
	withMail := score(t, case10([]domain.Candidate{account("ig", "https://www.instagram.com/kevin.example/")},
		fact("hobby", "ig", "hobby", "CTF"), fact("event", "ig", "public_event", "Orbit CTF 2026"), fact("mail", "ig", "email", "kevin@example.org")), p)
	if len(withMail.Remediation.Options) == 0 {
		t.Fatal("no remediation option")
	}
	threshold := p.Remediation.ScenarioThreshold
	for _, o := range withMail.Remediation.Options {
		if s, ok := o.Support["community_event"]; ok && s >= threshold-1e-9 {
			t.Errorf("option %v leaves community_event open at %.2f", o.Categories, s)
		}
	}
}

// Adding any one fact to any account never lowers PES 1.0 or withdraws it.
func TestAddingAFactNeverLowersPES10(t *testing.T) {
	p := policy10(t)
	pool := []domain.Evidence{
		fact("x", "", "email", "kevin@example.org"), fact("x", "", "email", "info@example.org"), fact("x", "", "phone", "+62 811 0000 0001"),
		fact("x", "", "workplace", "Orbit University"), fact("x", "", "workplace", "Example Corp"), fact("x", "", "role", "Lab assistant"),
		fact("x", "", "role", "Club treasurer"), fact("x", "", "education", "Orbit University"), fact("x", "", "hobby", "CTF"),
		fact("x", "", "public_event", "Orbit CTF 2026"), fact("x", "", "location", "Orbit City"), fact("x", "", "identifier", "NIM 0000000001"),
		fact("x", "", "professional_relationship", "Supervisor Rina"), fact("x", "", "personal_relationship", "Sister Rina"),
	}
	accounts := []domain.Candidate{account("ig", "https://www.instagram.com/kevin.example/"), account("gh", "https://github.com/kevinexample")}
	on := func(e domain.Evidence, id, candidate string) domain.Evidence {
		e.ID, e.CandidateID = id, candidate
		e.Sources = []domain.Source{{URL: "https://example.org/" + id, ObservedAt: "2026-11-01T00:00:00Z", Collector: "fixture"}}
		return e
	}
	for i := range pool {
		for j := range pool {
			base := []domain.Evidence{on(pool[i], "a", "ig"), on(pool[j], "b", "gh")}
			before, err := Calculate(case10(accounts, base...), p)
			if err != nil {
				t.Fatal(err)
			}
			if before.PES == nil {
				continue
			}
			for k := range pool {
				for _, cand := range []string{"ig", "gh"} {
					after, err := Calculate(case10(accounts, append(append([]domain.Evidence(nil), base...), on(pool[k], "c", cand))...), p)
					if err != nil {
						t.Fatal(err)
					}
					if after.PES == nil || *after.PES < *before.PES {
						t.Fatalf("%s=%q + %s=%q, adding %s=%q on %s: %.1f -> %v (%s)", pool[i].Type, pool[i].Value, pool[j].Type, pool[j].Value, pool[k].Type, pool[k].Value, cand, *before.PES, after.PES, after.Vector)
					}
				}
			}
		}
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
