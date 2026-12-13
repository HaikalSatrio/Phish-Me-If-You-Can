package scoring

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// Shapley attribution of PES (RQ1). The players are the scored facts: every
// eligible observed fact and every counted derived clue, plus, under PES 1.0,
// every confirmed own account. The value of a set of players is the PES that
// set alone would receive under the same policy, with the empty set worth
// zero, so the attributions sum to the PES. PES 1.0 never falls when a player
// joins, so no value is negative; under the experimental formula
// discoverability and linkability are means, so a weak fact can lower the
// score and receive a negative value.

// exactLimit bounds exact computation (2^n coalitions); larger games use
// permutation sampling with a seed taken from the input and policy hashes.
const (
	exactLimit       = 16
	sampledOrderings = 5000
)

// channelIndex marks the ChannelToken prerequisite in a game's scenario list.
// It never matches a fact category; support resolves it against every contact
// category instead of one.
const channelIndex = -1

// player is one scored fact or, under PES 1.0, one confirmed own account.
type player struct {
	id, candidate, category, value, source string
	evidence                               []string
	observed                               bool
	disc, link                             float64
	// generic marks an organization mailbox: a contact channel for
	// scenarios, but not a direct personal route for PES 1.0 CC.
	generic bool
	// account, messaging and domain describe an account player.
	account, messaging bool
	domain             string
}

// direct reports whether the fact is a personal email or phone number.
func (pl player) direct() bool { return directCategories[pl.category] && !pl.generic }

// game evaluates PES for sets of players.
type game struct {
	players    []player
	categories map[string]int // policy categories only
	contact    []int
	context    []int
	scenarios  [][]int
	scenarioID []string
	weights    [5]float64
	weightSum  float64
	pes10      bool
}

func newGame(players []player, p domain.Policy) *game {
	g := &game{players: players, categories: map[string]int{}, pes10: p.Formula == domain.FormulaPES10Draft}
	index := func(t string) int {
		if i, ok := g.categories[t]; ok {
			return i
		}
		g.categories[t] = len(g.categories)
		return g.categories[t]
	}
	for _, t := range p.ContactTypes {
		g.contact = append(g.contact, index(t))
	}
	for _, t := range p.ContextTypes {
		g.context = append(g.context, index(t))
	}
	ids := make([]string, 0, len(p.Scenarios))
	for id := range p.Scenarios {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := []int{}
		for _, t := range p.Scenarios[id] {
			if t == ChannelToken {
				s = append(s, channelIndex)
				continue
			}
			s = append(s, index(t))
		}
		g.scenarios = append(g.scenarios, s)
		g.scenarioID = append(g.scenarioID, id)
	}
	for i, n := range Names {
		g.weights[i] = p.Weights[n]
		g.weightSum += p.Weights[n]
	}
	return g
}

// coalition accumulates the parts of PES that a set of players determines.
type coalition struct {
	g                 *game
	members, observed int
	disc, link        float64
	count             []int
	// PES 1.0: personal contacts, messaging accounts and the sites of the
	// own accounts in the coalition.
	direct, messaging int
	domains           map[string]bool
}

func (g *game) empty() *coalition {
	return &coalition{g: g, count: make([]int, len(g.categories)), domains: map[string]bool{}}
}

func (c *coalition) add(i int) {
	pl := c.g.players[i]
	c.members++
	if pl.observed {
		c.observed++
		c.disc += pl.disc
		c.link += pl.link
	}
	if k, ok := c.g.categories[pl.category]; ok {
		c.count[k]++
	}
	if pl.direct() {
		c.direct++
	}
	if pl.account {
		c.domains[pl.domain] = true
		if pl.messaging {
			c.messaging++
		}
	}
}

// value mirrors Calculate: the PES 1.0 score on 0..10, or the experimental
// dimensions on 0..100.
func (c *coalition) value() float64 {
	if c.members == 0 {
		return 0
	}
	if c.g.pes10 {
		return c.vector().score()
	}
	var dims [5]float64
	if c.observed > 0 {
		dims[0] = c.disc / float64(c.observed)
		dims[1] = c.link / float64(c.observed)
	}
	for _, k := range c.g.contact {
		if c.count[k] > 0 {
			dims[2] = 1
		}
	}
	present := 0
	for _, k := range c.g.context {
		if c.count[k] > 0 {
			present++
		}
	}
	dims[3] = float64(present) / float64(len(c.g.context))
	for i := range c.g.scenarios {
		dims[4] = math.Max(dims[4], c.support(i))
	}
	total := 0.0
	for i, d := range dims {
		total += d * c.g.weights[i]
	}
	return total / c.g.weightSum * 100
}

// support is the fraction of scenario i's story prerequisites the coalition
// meets. The channel prerequisite is a gate, not a point of support: an unmet
// channel (no contact category, and no own account with direct messages under
// PES 1.0) closes the scenario outright, while a met channel adds nothing and
// leaves the story to stand on its own facts. A policy that lists only the
// channel is complete whenever the person is reachable.
func (c *coalition) support(i int) float64 {
	s := c.g.scenarios[i]
	met, total, channel := 0, 0, false
	for _, k := range s {
		if k == channelIndex {
			channel = c.hasContact()
			continue
		}
		total++
		if c.count[k] > 0 {
			met++
		}
	}
	return scenarioSupport(met, total, channel)
}

// hasContact reports whether any contact category has a fact in the coalition,
// or, under PES 1.0, whether it holds an own account strangers can message.
func (c *coalition) hasContact() bool {
	if c.messaging > 0 {
		return true
	}
	for _, k := range c.g.contact {
		if c.count[k] > 0 {
			return true
		}
	}
	return false
}

// shapley returns each group's Shapley value, where a group is a set of
// players that joins or leaves together (one fact, or one account's facts).
func (g *game) shapley(groups [][]int, seed uint64) ([]float64, string, int) {
	if len(groups) <= exactLimit {
		return g.exactShapley(groups), "exact", 0
	}
	return g.sampledShapley(groups, seed, sampledOrderings), "permutation_sampling", sampledOrderings
}

// exactShapley evaluates all 2^n coalitions.
func (g *game) exactShapley(groups [][]int) []float64 {
	n := len(groups)
	phi := make([]float64, n)
	if n == 0 {
		return phi
	}
	values := make([]float64, 1<<n)
	for mask := range values {
		c := g.empty()
		for i, group := range groups {
			if mask&(1<<i) != 0 {
				for _, p := range group {
					c.add(p)
				}
			}
		}
		values[mask] = c.value()
	}
	// weight[s] = s!(n-s-1)!/n!
	weight := make([]float64, n)
	for s := range weight {
		weight[s] = math.Exp(lfact(s) + lfact(n-s-1) - lfact(n))
	}
	for mask := range values {
		size := popcount(mask)
		for i := range groups {
			if mask&(1<<i) == 0 {
				phi[i] += weight[size] * (values[mask|1<<i] - values[mask])
			}
		}
	}
	return phi
}

// sampledShapley averages marginal contributions over random orderings.
// Every ordering's contributions sum to the full set's value, so the
// estimates keep that sum exactly; individual values carry sampling error.
func (g *game) sampledShapley(groups [][]int, seed uint64, orderings int) []float64 {
	n := len(groups)
	phi := make([]float64, n)
	if n == 0 || orderings < 1 {
		return phi
	}
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	for range orderings {
		rng.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
		c := g.empty()
		before := 0.0
		for _, i := range order {
			for _, p := range groups[i] {
				c.add(p)
			}
			after := c.value()
			phi[i] += after - before
			before = after
		}
	}
	for i := range phi {
		phi[i] /= float64(orderings)
	}
	return phi
}

func lfact(n int) float64 {
	v, _ := math.Lgamma(float64(n + 1))
	return v
}

func popcount(x int) int {
	n := 0
	for ; x != 0; x &= x - 1 {
		n++
	}
	return n
}

// attribute fills r.Attributions for a scored report.
func attribute(r *domain.Report, c domain.Case, p domain.Policy, players []player) {
	g := newGame(players, p)
	seed := seedFrom(r.InputSHA256, r.PolicySHA256)

	facts := make([][]int, len(players))
	for i := range players {
		facts[i] = []int{i}
	}
	factPhi, method, samples := g.shapley(facts, seed)

	accountIndex := map[string]int{}
	accounts := [][]int{}
	accountIDs := []string{}
	for i, pl := range players {
		k, ok := accountIndex[pl.candidate]
		if !ok {
			k = len(accounts)
			accountIndex[pl.candidate] = k
			accounts = append(accounts, nil)
			accountIDs = append(accountIDs, pl.candidate)
		}
		accounts[k] = append(accounts[k], i)
	}
	accountPhi, accountMethod, accountSamples := g.shapley(accounts, seed)

	all := g.empty()
	for i := range players {
		all.add(i)
	}
	out := &domain.Attributions{Method: method, Samples: samples, AccountMethod: accountMethod, AccountSamples: accountSamples, Total: round4(all.value()), Facts: []domain.Attribution{}, Accounts: []domain.Attribution{}}
	for i, pl := range players {
		out.Facts = append(out.Facts, domain.Attribution{ID: pl.id, CandidateID: pl.candidate, Category: pl.category, Value: pl.value, Source: pl.source, EvidenceIDs: pl.evidence, Shapley: round4(factPhi[i])})
	}
	labels := map[string]string{}
	for _, cand := range c.Candidates {
		labels[cand.ID] = cand.Label
		if labels[cand.ID] == "" {
			labels[cand.ID] = cand.ProfileURL
		}
	}
	for k, id := range accountIDs {
		evidenceIDs := []string{}
		for _, i := range accounts[k] {
			evidenceIDs = append(evidenceIDs, players[i].evidence...)
		}
		out.Accounts = append(out.Accounts, domain.Attribution{ID: id, CandidateID: id, Value: labels[id], Source: "account", EvidenceIDs: evidenceIDs, Shapley: round4(accountPhi[k])})
	}
	for _, list := range [][]domain.Attribution{out.Facts, out.Accounts} {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Shapley != list[j].Shapley {
				return list[i].Shapley > list[j].Shapley
			}
			return list[i].ID < list[j].ID
		})
	}
	r.Attributions = out
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func seedFrom(hashes ...string) uint64 {
	var seed uint64
	for _, h := range hashes {
		if b, err := hex.DecodeString(h); err == nil && len(b) >= 8 {
			seed ^= binary.BigEndian.Uint64(b[:8])
		}
	}
	return seed
}
