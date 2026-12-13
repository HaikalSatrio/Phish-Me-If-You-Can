package scoring

import (
	"math"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// Closing the story prerequisites closes a scenario, and so does closing every
// contact when the story facts remain: the channel is a gate, so either side
// of it can shut the scenario.
func TestRemediationClosesEitherTheStoryOrTheChannel(t *testing.T) {
	p := domain.Policy{
		Version:       "v",
		Weights:       map[string]float64{"discoverability": 1, "linkability": 1, "contactability": 1, "context_richness": 1, "scenario_support": 1},
		ContactTypes:  []string{"email", "phone"},
		ContextTypes:  []string{"hobby"},
		Scenarios:     map[string][]string{"community_event": {"hobby", ChannelToken}},
		Remediation:   &domain.RemediationPolicy{ScenarioThreshold: 0.5, DefaultCost: 1},
	}
	players := []player{
		{id: "hobby", candidate: "a", category: "hobby", source: "derived", evidence: []string{"e1"}},
		{id: "mail", candidate: "a", category: "email", source: "derived", evidence: []string{"e2"}},
		{id: "phone", candidate: "a", category: "phone", source: "derived", evidence: []string{"e3"}},
	}
	var r domain.Report
	remediate(&r, p, players)
	m := r.Remediation
	if m == nil || len(m.Options) == 0 {
		t.Fatal("expected a remediation option")
	}
	sawStory, sawChannel := false, false
	for _, o := range m.Options {
		hidden := map[string]bool{}
		for _, cat := range o.Categories {
			hidden[cat] = true
		}
		story := hidden["hobby"]
		channel := hidden["email"] && hidden["phone"]
		if !story && !channel {
			t.Fatalf("cut does not close the scenario: %+v", o.Categories)
		}
		sawStory = sawStory || story
		sawChannel = sawChannel || channel
	}
	if !sawStory || !sawChannel {
		t.Fatalf("expected both a story cut and a channel cut: story=%v channel=%v", sawStory, sawChannel)
	}
}

func remediationGame(t *testing.T) ([]player, domain.Policy) {
	t.Helper()
	_, p := derivedFixture(t)
	players := []player{
		{id: "hobby", candidate: "a", category: "hobby", source: "derived", evidence: []string{"e1"}},
		{id: "event-1", candidate: "a", category: "public_event", source: "derived", evidence: []string{"e1"}},
		{id: "event-2", candidate: "b", category: "public_event", source: "observed", observed: true, disc: 0.6, link: 0.9, evidence: []string{"e2"}},
		{id: "school", candidate: "a", category: "education", source: "derived", evidence: []string{"e1"}},
		{id: "mail", candidate: "b", category: "email", source: "observed", observed: true, disc: 0.9, link: 0.9, evidence: []string{"e3"}},
		{id: "job", candidate: "b", category: "workplace", source: "observed", observed: true, disc: 0.5, link: 0.9, evidence: []string{"e4"}},
	}
	return players, p
}

// openAfter reports whether any scenario stays at or above the threshold
// once the players outside keep are hidden.
func openAfter(g *game, keep []bool, threshold float64) bool {
	c := g.empty()
	for i, k := range keep {
		if k {
			c.add(i)
		}
	}
	for i := range g.scenarios {
		if c.support(i) >= threshold-1e-9 {
			return true
		}
	}
	return false
}

// The cheapest option equals the cheapest set of individual facts found by
// brute force, so cutting whole categories loses nothing.
func TestRemediationMatchesBruteForce(t *testing.T) {
	players, p := remediationGame(t)
	var r domain.Report
	remediate(&r, p, players)
	m := r.Remediation
	g := newGame(players, p)
	all := g.empty()
	for i := range players {
		all.add(i)
	}
	want := 0
	for i := range g.scenarios {
		if all.support(i) >= p.Remediation.ScenarioThreshold-1e-9 {
			want++
		}
	}
	if m == nil || len(m.Options) == 0 || len(m.OpenScenarios) != want {
		t.Fatalf("expected options for %d open scenarios: %+v", want, m)
	}
	best := math.Inf(1)
	for mask := range 1 << len(players) {
		keep := make([]bool, len(players))
		cost := 0.0
		for i, pl := range players {
			keep[i] = mask&(1<<i) == 0
			if !keep[i] {
				if v, ok := p.Remediation.Costs[pl.category]; ok {
					cost += v
				} else {
					cost += p.Remediation.DefaultCost
				}
			}
		}
		if cost < best && !openAfter(g, keep, p.Remediation.ScenarioThreshold) {
			best = cost
		}
	}
	if !near(m.Options[0].Cost, best, 1e-9) {
		t.Fatalf("cheapest option costs %v, brute force finds %v", m.Options[0].Cost, best)
	}
}

// Every option closes all scenarios, is minimal, is priced by its actions,
// and options come cheapest first.
func TestRemediationOptionsAreMinimalCuts(t *testing.T) {
	players, p := remediationGame(t)
	var r domain.Report
	remediate(&r, p, players)
	g := newGame(players, p)
	hide := func(categories []string) []bool {
		keep := make([]bool, len(players))
		for i, pl := range players {
			keep[i] = true
			for _, c := range categories {
				if pl.category == c {
					keep[i] = false
				}
			}
		}
		return keep
	}
	for n, o := range r.Remediation.Options {
		if openAfter(g, hide(o.Categories), p.Remediation.ScenarioThreshold) {
			t.Fatalf("option %v leaves a scenario open", o.Categories)
		}
		for i := range o.Categories {
			fewer := append(append([]string{}, o.Categories[:i]...), o.Categories[i+1:]...)
			if !openAfter(g, hide(fewer), p.Remediation.ScenarioThreshold) {
				t.Fatalf("option %v is not minimal: %v suffices", o.Categories, fewer)
			}
		}
		total := 0.0
		for _, a := range o.Actions {
			total += a.Cost
		}
		if !near(total, o.Cost, 1e-9) || len(o.Actions) == 0 {
			t.Fatalf("option %v cost %v does not match its actions %v", o.Categories, o.Cost, total)
		}
		for id, s := range o.Support {
			if s >= p.Remediation.ScenarioThreshold {
				t.Fatalf("option %v reports %s still at %v", o.Categories, id, s)
			}
		}
		if n > 0 && r.Remediation.Options[n-1].Cost > o.Cost {
			t.Fatal("options not ordered by cost")
		}
		if o.PESAfter >= r.Remediation.PESBefore {
			t.Fatalf("option %v does not lower PES: %v -> %v", o.Categories, r.Remediation.PESBefore, o.PESAfter)
		}
	}
}

// Raising a category's cost moves the plan away from it.
func TestRemediationFollowsCosts(t *testing.T) {
	players, p := remediationGame(t)
	cheapest := func() []string {
		var r domain.Report
		remediate(&r, p, players)
		return r.Remediation.Options[0].Categories
	}
	first := cheapest()
	rp := *p.Remediation
	rp.Costs = map[string]float64{}
	for k, v := range p.Remediation.Costs {
		rp.Costs[k] = v
	}
	// Every cut in this game needs email or public_event, so price only one.
	expensive := first[0]
	rp.Costs[expensive] = 50
	p.Remediation = &rp
	for _, c := range cheapest() {
		if c == expensive {
			t.Fatalf("expensive category %s still chosen first (was %v)", c, first)
		}
	}
}

func TestRemediationWithNoOpenScenario(t *testing.T) {
	_, p := derivedFixture(t)
	var r domain.Report
	remediate(&r, p, []player{{id: "job", category: "workplace", source: "observed", observed: true, disc: 0.5, link: 0.5}})
	if r.Remediation == nil || len(r.Remediation.OpenScenarios) != 0 || len(r.Remediation.Options) != 0 {
		t.Fatalf("expected no open scenarios and no options: %+v", r.Remediation)
	}
}

// Calculate attaches remediation only under a policy that asks for it.
func TestRemediationInReports(t *testing.T) {
	c, p := derivedFixture(t)
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.PES == nil || r.Remediation == nil || !near(r.Remediation.PESBefore, *r.PES, 0.006) {
		t.Fatalf("v2 report lacks remediation or its PES differs: %+v", r.Remediation)
	}
	c, p = fixture(t)
	if r, err = Calculate(c, p); err != nil || r.Remediation != nil {
		t.Fatalf("v1 report should carry no remediation: %v %+v", err, r.Remediation)
	}
}

func TestRemediationPolicyValidation(t *testing.T) {
	for name, change := range map[string]func(*domain.RemediationPolicy){
		"zero threshold": func(r *domain.RemediationPolicy) { r.ScenarioThreshold = 0 },
		"threshold > 1":  func(r *domain.RemediationPolicy) { r.ScenarioThreshold = 1.2 },
		"zero default":   func(r *domain.RemediationPolicy) { r.DefaultCost = 0 },
		"negative cost":  func(r *domain.RemediationPolicy) { r.Costs = map[string]float64{"email": -1} },
		"empty category": func(r *domain.RemediationPolicy) { r.Costs = map[string]float64{"": 1} },
		"infinite cost":  func(r *domain.RemediationPolicy) { r.Costs = map[string]float64{"email": math.Inf(1)} },
		"not-a-number":   func(r *domain.RemediationPolicy) { r.DefaultCost = math.NaN() },
	} {
		_, p := derivedFixture(t)
		rp := *p.Remediation
		change(&rp)
		p.Remediation = &rp
		if Validate(p) == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
