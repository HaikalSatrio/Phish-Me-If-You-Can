package scoring

import (
	"reflect"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func fixture(t *testing.T) (domain.Case, domain.Policy) {
	t.Helper()
	var c domain.Case
	var p domain.Policy
	if err := storage.Read("../../fixtures/kevin.json", &c); err != nil {
		t.Fatal(err)
	}
	if err := storage.Read("../../configs/experimental-v1.json", &p); err != nil {
		t.Fatal(err)
	}
	return c, p
}

func TestDuplicateResistanceAndReproducibility(t *testing.T) {
	c, p := fixture(t)
	first, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	copy := c.Evidence[0]
	copy.ID = "duplicate"
	c.Evidence = append(c.Evidence, copy)
	second, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Dimensions, second.Dimensions) || *first.PES != *second.PES {
		t.Fatal("duplicate changed scoring")
	}
	n, err := evidence.Normalize(c)
	if err != nil {
		t.Fatal(err)
	}
	again, err := evidence.Normalize(n)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(n, again) {
		t.Fatal("normalization is not idempotent")
	}
}

func TestPlaceholderValuesAreNotFacts(t *testing.T) {
	c, p := fixture(t)
	first, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"-", "—", " . "} {
		e := c.Evidence[0]
		e.ID, e.Type, e.Value = "placeholder-"+v, "name", v
		c.Evidence = append(c.Evidence, e)
	}
	second, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Dimensions, second.Dimensions) || *first.PES != *second.PES || len(second.ExcludedIDs) != len(first.ExcludedIDs)+3 {
		t.Fatalf("placeholder display names were scored: %+v", second.Dimensions)
	}
}

func TestAbstentionAndCoverage(t *testing.T) {
	for _, name := range []string{"empty", "low_identity", "failed_source", "contradiction"} {
		t.Run(name, func(t *testing.T) {
			c, p := fixture(t)
			switch name {
			case "empty":
				c.Evidence = nil
			case "low_identity":
				for i := range c.Candidates {
					c.Candidates[i].Confidence = 0.1
					c.Candidates[i].Decision = "PENDING"
				}
			case "failed_source":
				for i := range c.Coverage {
					c.Coverage[i].Status = "FAILED"
				}
			case "contradiction":
				for i := range c.Candidates {
					c.Candidates[i].Contradictions = []string{"conflicting identifier"}
				}
			}
			r, err := Calculate(c, p)
			if err != nil {
				t.Fatal(err)
			}
			if r.PES != nil || r.Status != "INSUFFICIENT_EVIDENCE" {
				t.Fatal("expected abstention")
			}
		})
	}
}

func TestInvalidInputs(t *testing.T) {
	c, p := fixture(t)
	c.Evidence[0].Sources = nil
	if _, err := Calculate(c, p); err == nil {
		t.Fatal("missing source accepted")
	}
	c, p = fixture(t)
	p.Weights["linkability"] = -1
	if _, err := Calculate(c, p); err == nil {
		t.Fatal("negative weight accepted")
	}
}

func TestScenarioPrerequisiteMustBeCollectable(t *testing.T) {
	c, p := fixture(t)
	p.Scenarios = map[string][]string{"typo_theme": {"workplase", "channel"}}
	if _, err := Calculate(c, p); err == nil || !strings.Contains(err.Error(), "workplase") {
		t.Fatalf("unknown prerequisite accepted: %v", err)
	}
	p.Scenarios = map[string][]string{"channel_only": {ChannelToken}}
	if err := Validate(p); err != nil {
		t.Fatalf("channel prerequisite rejected: %v", err)
	}
}

func TestDifferentProfiles(t *testing.T) {
	c, p := fixture(t)
	a, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.Read("../../fixtures/laura.json", &c); err != nil {
		t.Fatal(err)
	}
	b, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if a.PES == nil || b.PES == nil || *a.PES == *b.PES {
		t.Fatal("expected distinct scores")
	}
}

func derivedFixture(t *testing.T) (domain.Case, domain.Policy) {
	t.Helper()
	c, _ := fixture(t)
	var p domain.Policy
	if err := storage.Read("../../configs/experimental-v2.json", &p); err != nil {
		t.Fatal(err)
	}
	// Keep only observed facts that leave hobby, event and education empty.
	kept := c.Evidence[:0]
	for _, e := range c.Evidence {
		if e.Type != "hobby" && e.Type != "public_event" {
			kept = append(kept, e)
		}
	}
	c.Evidence = kept
	text := domain.Evidence{CandidateID: "kevin-profile", Type: "page_description", Status: "OBSERVED", Confidence: 0.95, Discoverability: 0.8, Sources: c.Evidence[0].Sources}
	text.ID, text.Value = "kevin-bio", "Kevin Example · Hobi: Bouldering · Pendidikan: SMA Negeri 8 Jakarta"
	c.Evidence = append(c.Evidence, text)
	return c, p
}

func TestDerivedCluesFillContextForAcceptedIdentities(t *testing.T) {
	c, p := derivedFixture(t)
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	categories := map[string]string{}
	for _, f := range r.DerivedFacts {
		categories[f.Category] = f.Value
		if f.CandidateID != "kevin-profile" || len(f.EvidenceIDs) == 0 || f.EvidenceIDs[0] != "kevin-bio" || f.Quote == "" || f.Rule == "" {
			t.Fatalf("derived fact without provenance: %+v", f)
		}
	}
	if categories["hobby"] != "Bouldering" || categories["education"] != "SMA Negeri 8 Jakarta" {
		t.Fatalf("labeled profile clues not counted: %+v", r.DerivedFacts)
	}
	if !reflect.DeepEqual(r.Dimensions["context_richness"].EvidenceIDs[len(r.Dimensions["context_richness"].EvidenceIDs)-1:], []string{"kevin-bio"}) {
		t.Fatalf("context does not cite the clue's source: %+v", r.Dimensions["context_richness"])
	}

	// The same policy without derived clues scores observed facts only.
	observedOnly := p
	observedOnly.DerivedClues = nil
	base, err := Calculate(c, observedOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(base.DerivedFacts) != 0 || r.Dimensions["context_richness"].Value <= base.Dimensions["context_richness"].Value || *r.PES <= *base.PES {
		t.Fatalf("derived clues changed nothing: %v vs %v", r.Dimensions["context_richness"], base.Dimensions["context_richness"])
	}
	if r.Dimensions["discoverability"].Value != base.Dimensions["discoverability"].Value || r.Dimensions["linkability"].Value != base.Dimensions["linkability"].Value {
		t.Fatal("derived clues must not change discoverability or linkability")
	}

	// Clues of an identity that is not accepted never count.
	for i := range c.Evidence {
		if c.Evidence[i].ID == "kevin-bio" {
			c.Evidence[i].CandidateID = "kevin-profile-other"
		}
	}
	other, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(other.DerivedFacts) != 0 {
		t.Fatalf("clues of an unaccepted identity were scored: %+v", other.DerivedFacts)
	}
}

// Location, an organization label and an ID number read from an accepted
// profile's own text reach derived_facts now that the policy maps their kinds.
func TestLocationOrganizationAndIdentifierAreDerivedFacts(t *testing.T) {
	c, p := derivedFixture(t)
	for i := range c.Evidence {
		if c.Evidence[i].ID == "kevin-bio" {
			c.Evidence[i].Value = "Kevin Example 2502490501 · Hobi: Bouldering · Pendidikan: SMA Negeri 8 Jakarta · Lokasi: Bekasi · Bekerja di: PT Contoh"
		}
	}
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range r.DerivedFacts {
		got[f.Category] = f.Value
	}
	if got["location"] != "Bekasi" {
		t.Fatalf("labeled location not counted: %+v", got)
	}
	if got["workplace"] != "PT Contoh" {
		t.Fatalf("labeled organization not counted as workplace: %+v", got)
	}
	if got["identifier"] != "2502490501" {
		t.Fatalf("number next to the name not counted as identifier: %+v", got)
	}
}

func TestDerivedCluePolicyValidation(t *testing.T) {
	_, p := derivedFixture(t)
	original := *p.DerivedClues
	if Validate(p) != nil {
		t.Fatal("experimental-v2 policy is invalid")
	}
	for name, change := range map[string]func(*domain.DerivedCluePolicy){
		"page scope":       func(d *domain.DerivedCluePolicy) { d.Scopes = []string{"page"} },
		"unknown category": func(d *domain.DerivedCluePolicy) { d.Kinds = map[string]string{"hobby": "favourite_colour"} },
		"empty":            func(d *domain.DerivedCluePolicy) { d.Kinds = nil },
		"common off":       func(d *domain.DerivedCluePolicy) { d.CommonKnowledge = &domain.CommonKnowledgePolicy{} },
		"common negative":  func(d *domain.DerivedCluePolicy) { d.CommonKnowledge = &domain.CommonKnowledgePolicy{Encyclopedia: -1, Press: 3} },
	} {
		d := original
		change(&d)
		p.DerivedClues = &d
		if Validate(p) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestProfileWithOnlyDerivedCluesIsScored(t *testing.T) {
	c, p := derivedFixture(t)
	kept := c.Evidence[:0]
	for _, e := range c.Evidence {
		if e.CandidateID != "kevin-profile" || e.ID == "kevin-bio" {
			kept = append(kept, e)
		}
	}
	c.Evidence = kept
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.PES == nil || r.Status != "EXPERIMENTAL" || r.Dimensions["discoverability"].Value != 0 || r.Dimensions["linkability"].Value != 0 || len(r.DerivedFacts) == 0 {
		t.Fatalf("profile text clues of an accepted identity not scored: %+v", r)
	}
	p.DerivedClues = nil
	if r, err = Calculate(c, p); err != nil || r.PES != nil {
		t.Fatalf("observed-only policy scored a profile without observed facts: %+v %v", r.PES, err)
	}
}

// A reviewer-confirmed identity whose collector confidence is zero still
// links its facts to the subject under v2; higher confidence is kept.
func TestConfirmedIdentityLinkability(t *testing.T) {
	linkability := func(confidence, floor float64) float64 {
		c, p := derivedFixture(t)
		p.ConfirmedLinkConfidence = floor
		for i := range c.Candidates {
			if c.Candidates[i].ID == "kevin-profile" {
				c.Candidates[i].Confidence = confidence
				c.Candidates[i].Decision = "CONFIRM"
			}
		}
		r, err := Calculate(c, p)
		if err != nil {
			t.Fatal(err)
		}
		if r.IdentityStates["kevin-profile"] != "ACCEPTED" || r.PES == nil {
			t.Fatalf("confirmed identity not scored: %v", r.IdentityStates)
		}
		return r.Dimensions["linkability"].Value
	}
	if got := linkability(0, 0); got != 0 {
		t.Fatalf("without a floor linkability should follow collector confidence 0, got %v", got)
	}
	floored, high := linkability(0, 0.9), linkability(0.95, 0.9)
	if floored <= 0 || high <= floored {
		t.Fatalf("floor not applied or lowered higher confidence: floored=%v high=%v", floored, high)
	}
	if !near(high, linkability(0.95, 0), 1e-12) {
		t.Fatal("floor changed an identity already above it")
	}
	var p domain.Policy
	if err := storage.Read("../../configs/experimental-v2.json", &p); err != nil || p.ConfirmedLinkConfidence != p.AcceptThreshold {
		t.Fatalf("v2 should floor confirmed identities at its accept threshold: %v %v", p.ConfirmedLinkConfidence, err)
	}
	p.ConfirmedLinkConfidence = 1.5
	if Validate(p) == nil {
		t.Fatal("confirmed_link_confidence above 1 accepted")
	}
}

// Result pages that refuse to be read do not hold back PES under v2; they are
// counted separately and named in the limitations. v1 keeps them in the gate.
func TestResultPageReadsAreOutsideTheCoverageGate(t *testing.T) {
	coverage := []domain.Coverage{
		{Source: "searxng:web", Status: "SUCCESS"},
		{Source: "instagram:profile", Status: "SUCCESS"},
		{Source: "web:page:1", Status: "SUCCESS"},
		{Source: "web:page:2", Status: "BLOCKED"},
		{Source: "web:page:3", Status: "FAILED"},
		{Source: "web:remaining-results", Status: "NOT_CHECKED"},
	}
	c, p := derivedFixture(t)
	c.Coverage = coverage
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	x := r.ExcludedCoverage
	if r.PES == nil || r.Coverage != 1 || x == nil || x.Completed != 1 || x.Total != 4 {
		t.Fatalf("v2 gate: pes=%v coverage=%v excluded=%+v", r.PES, r.Coverage, x)
	}
	noted := false
	for _, l := range r.Limitations {
		noted = noted || strings.Contains(l, "3 of 4 result-page reads")
	}
	if !noted {
		t.Fatalf("unread pages not named in limitations: %v", r.Limitations)
	}
	c, p = fixture(t)
	c.Coverage = coverage
	if r, err = Calculate(c, p); err != nil || r.PES != nil || r.ExcludedCoverage != nil || !near(r.Coverage, 3.0/6, 1e-9) {
		t.Fatalf("v1 should keep page reads in the gate: %v pes=%v coverage=%v", err, r.PES, r.Coverage)
	}
	_, p = derivedFixture(t)
	p.CoverageExcludes = []string{" "}
	if Validate(p) == nil {
		t.Fatal("blank coverage exclusion accepted")
	}
}
