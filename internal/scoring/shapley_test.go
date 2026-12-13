package scoring

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func sum(list []domain.Attribution) float64 {
	total := 0.0
	for _, a := range list {
		total += a.Shapley
	}
	return total
}

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

// The channel prerequisite is a gate, not a point of support: an unmet
// channel closes the scenario outright, while a met channel adds nothing. A
// phone or messaging account satisfies the gate even when no email is public,
// but the story still has to stand on its own facts.
func TestChannelPrerequisiteCountsAnyContact(t *testing.T) {
	p := domain.Policy{
		Version:       "v",
		Weights:       map[string]float64{"discoverability": 1, "linkability": 1, "contactability": 1, "context_richness": 1, "scenario_support": 1},
		ContactTypes:  []string{"email", "phone", "messaging_account"},
		ContextTypes:  []string{"hobby"},
		Scenarios:     map[string][]string{"community_event": {"hobby", ChannelToken}},
	}
	players := []player{
		{id: "hobby", category: "hobby", observed: true, disc: 0.5, link: 0.5},
		{id: "phone", category: "phone", observed: true, disc: 0.5, link: 0.5},
		{id: "dm", category: "messaging_account", observed: true, disc: 0.5, link: 0.5},
	}
	g := newGame(players, p)

	// The hobby alone is met, but no channel reaches the person, so the
	// scenario is closed rather than half open.
	hobby := g.empty()
	hobby.add(0)
	if got := hobby.support(0); got != 0 {
		t.Fatalf("a closed channel should close the scenario: %v", got)
	}

	// A phone opens the gate; the hobby then carries the whole story.
	phone := g.empty()
	phone.add(0)
	phone.add(1)
	if got := phone.support(0); got != 1.0 {
		t.Fatalf("a met channel plus the story fact should be complete: %v", got)
	}

	dm := g.empty()
	dm.add(0)
	dm.add(2)
	if got := dm.support(0); got != 1.0 {
		t.Fatalf("a messaging account should open the gate: %v", got)
	}

	// A reachable person with no story fact is not a scenario at all: the
	// channel gets the message nowhere without a pretext to write on.
	contact := g.empty()
	contact.add(1)
	if got := contact.support(0); got != 0 {
		t.Fatalf("channel alone should not satisfy a story prerequisite: %v", got)
	}
}

// Efficiency: fact and account attributions each add up to the PES.
func TestAttributionsSumToPES(t *testing.T) {
	for name, load := range map[string]func(*testing.T) (domain.Case, domain.Policy){"observed": fixture, "derived": derivedFixture} {
		c, p := load(t)
		r, err := Calculate(c, p)
		if err != nil {
			t.Fatal(err)
		}
		a := r.Attributions
		if r.PES == nil || a == nil || a.Method != "exact" || len(a.Facts) == 0 || len(a.Accounts) != 1 {
			t.Fatalf("%s: missing attributions: %+v", name, a)
		}
		if !near(a.Total, *r.PES, 0.006) || !near(sum(a.Facts), a.Total, 0.001) || !near(sum(a.Accounts), a.Total, 0.001) {
			t.Fatalf("%s: attributions %v / %v do not add up to PES %v (total %v)", name, sum(a.Facts), sum(a.Accounts), *r.PES, a.Total)
		}
		for _, f := range a.Facts {
			if len(f.EvidenceIDs) == 0 || f.CandidateID == "" || (f.Source != "observed" && f.Source != "derived") {
				t.Fatalf("%s: attribution without provenance: %+v", name, f)
			}
		}
		for i := 1; i < len(a.Facts); i++ {
			if a.Facts[i-1].Shapley < a.Facts[i].Shapley {
				t.Fatalf("%s: facts not ranked by contribution", name)
			}
		}
	}
}

func TestNoAttributionsWithoutPES(t *testing.T) {
	c, p := fixture(t)
	c.Coverage = []domain.Coverage{{Source: "searxng:web", Status: "FAILED"}}
	r, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.PES != nil || r.Attributions != nil {
		t.Fatalf("attributions without a reported PES: %+v", r.Attributions)
	}
}

func TestAttributionsAreDeterministic(t *testing.T) {
	c, p := derivedFixture(t)
	first, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Attributions, second.Attributions) {
		t.Fatal("attributions changed between identical runs")
	}
}

func syntheticGame(t *testing.T, players []player) *game {
	t.Helper()
	_, p := derivedFixture(t)
	return newGame(players, p)
}

func singletons(n int) [][]int {
	out := make([][]int, n)
	for i := range out {
		out[i] = []int{i}
	}
	return out
}

// Symmetry: interchangeable facts get equal value. Null player: a fact that
// changes no coalition's score gets zero.
func TestShapleySymmetryAndNullPlayer(t *testing.T) {
	g := syntheticGame(t, []player{
		{id: "hobby-a", category: "hobby", source: "derived"},
		{id: "hobby-b", category: "hobby", source: "derived"},
		{id: "event", category: "public_event", source: "derived"},
		{id: "unscored", category: "favourite_colour", source: "derived"},
		{id: "email", category: "email", observed: true, disc: 0.8, link: 0.5},
	})
	phi := g.exactShapley(singletons(5))
	if !near(phi[0], phi[1], 1e-9) || phi[0] <= 0 {
		t.Fatalf("interchangeable hobbies valued differently: %v", phi)
	}
	if !near(phi[3], 0, 1e-9) {
		t.Fatalf("fact outside every category received value: %v", phi[3])
	}
	all := g.empty()
	for i := range 5 {
		all.add(i)
	}
	if !near(phi[0]+phi[1]+phi[2]+phi[3]+phi[4], all.value(), 1e-9) {
		t.Fatal("exact values do not add up to the full score")
	}
}

// A fact that lowers mean discoverability is reported as a negative value.
func TestWeakObservedFactCanBeNegative(t *testing.T) {
	g := syntheticGame(t, []player{
		{id: "strong", category: "username", observed: true, disc: 1, link: 1},
		{id: "weak", category: "website", observed: true, disc: 0, link: 0},
	})
	phi := g.exactShapley(singletons(2))
	if phi[1] >= 0 || phi[0] <= 0 {
		t.Fatalf("weak fact should lower the score: %v", phi)
	}
}

// Sampling estimates the exact values and keeps their sum exactly.
func TestSampledShapleyApproximatesExact(t *testing.T) {
	categories := []string{"hobby", "public_event", "education", "role", "email", "workplace", "username", "professional_relationship"}
	players := []player{}
	for i := range 12 {
		players = append(players, player{id: fmt.Sprint(i), category: categories[i%len(categories)], observed: i%3 == 0, disc: float64(i%5) / 4, link: float64(i%4) / 3})
	}
	g := syntheticGame(t, players)
	exact := g.exactShapley(singletons(12))
	sampled := g.sampledShapley(singletons(12), 42, 20000)
	again := g.sampledShapley(singletons(12), 42, 20000)
	total, sampledTotal := 0.0, 0.0
	for i := range exact {
		total += exact[i]
		sampledTotal += sampled[i]
		if !near(exact[i], sampled[i], 0.35) {
			t.Fatalf("player %d: sampled %.3f far from exact %.3f", i, sampled[i], exact[i])
		}
	}
	if !near(total, sampledTotal, 1e-6) || !reflect.DeepEqual(sampled, again) {
		t.Fatal("sampling lost the total or is not reproducible for a seed")
	}
}

// Games above the exact limit switch to sampling and still add up.
func TestLargeGamesUseSampling(t *testing.T) {
	players := []player{}
	for i := range exactLimit + 4 {
		players = append(players, player{id: fmt.Sprint(i), category: []string{"hobby", "email", "role", "username"}[i%4], observed: i%2 == 0, disc: 0.5, link: 0.25})
	}
	g := syntheticGame(t, players)
	phi, method, samples := g.shapley(singletons(len(players)), 7)
	all := g.empty()
	for i := range players {
		all.add(i)
	}
	total := 0.0
	for _, v := range phi {
		total += v
	}
	if method != "permutation_sampling" || samples != sampledOrderings || !near(total, all.value(), 1e-6) {
		t.Fatalf("large game: method=%s samples=%d total=%v want %v", method, samples, total, all.value())
	}
}
