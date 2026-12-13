package scoring

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// Remediation (RQ2) as a minimum-cost cut of the exposure graph. A scenario
// prerequisite stays met while any fact of its category is public, so
// breaking it means hiding every fact of that category on every account. A
// set of categories is a cut when every scenario's support falls below the
// threshold. A scenario needs its prerequisites together, which makes this a
// minimum-cost hitting set rather than a max-flow cut; the few categories a
// policy names allow exact enumeration of all subsets.

const (
	cutLimit           = 20
	remediationOptions = 3
)

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// remediate fills r.Remediation for a scored report.
func remediate(r *domain.Report, p domain.Policy, players []player) {
	rp := p.Remediation
	g := newGame(players, p)
	all := g.empty()
	for i := range players {
		all.add(i)
	}
	out := &domain.Remediation{Threshold: rp.ScenarioThreshold, Method: "exact", OpenScenarios: []string{}, PESBefore: round2(all.value()), Options: []domain.RemediationOption{}}
	r.Remediation = out
	open := func(c *coalition, i int) bool { return c.support(i) >= rp.ScenarioThreshold-1e-9 }
	names := make([]string, len(g.categories))
	for name, k := range g.categories {
		names[k] = name
	}
	cost := func(pl player) float64 {
		if v, ok := rp.Costs[pl.category]; ok {
			return v
		}
		return rp.DefaultCost
	}
	if g.pes10 {
		targets, ok := stagedTargets(g, players, all, cost)
		out.Targets = targets
		if !ok {
			r.Limitations = append(r.Limitations, fmt.Sprintf("Step-by-step targets were not computed: more than %d categories hold a fact.", cutLimit))
		}
	}
	candidates := map[int]bool{}
	for i, id := range g.scenarioID {
		if !open(all, i) {
			continue
		}
		out.OpenScenarios = append(out.OpenScenarios, id)
		for _, k := range g.scenarios[i] {
			if k == channelIndex {
				// Closing a channel prerequisite hides every present contact
				// category, so all of them are cuttable, not one. An own
				// account with direct messages keeps the channel open
				// whatever is hidden, which the enumeration below sees.
				for _, contact := range g.contact {
					if all.count[contact] > 0 {
						candidates[contact] = true
					}
				}
				continue
			}
			if all.count[k] > 0 {
				candidates[k] = true
			}
		}
	}
	if len(out.OpenScenarios) == 0 {
		return
	}
	cut := make([]int, 0, len(candidates))
	for k := range candidates {
		cut = append(cut, k)
	}
	sort.Slice(cut, func(i, j int) bool { return names[cut[i]] < names[cut[j]] })
	if len(cut) > cutLimit {
		out.Method = "not_computed"
		r.Limitations = append(r.Limitations, fmt.Sprintf("Remediation was not computed: %d categories exceed the exact limit of %d.", len(cut), cutLimit))
		return
	}
	// bit[k] is the mask bit of policy category k, or 0 when k is not cuttable.
	bit := make([]int, len(names))
	for b, k := range cut {
		bit[k] = 1 << b
	}
	hidden := func(pl player, mask int) bool {
		k, ok := g.categories[pl.category]
		return ok && bit[k]&mask != 0
	}
	remaining := func(mask int) *coalition {
		c := g.empty()
		for i, pl := range players {
			if !hidden(pl, mask) {
				c.add(i)
			}
		}
		return c
	}
	// Hiding more categories never raises a support, so a cut is minimal
	// when no single category can be dropped from it.
	valid := make([]bool, 1<<len(cut))
	for mask := range valid {
		c := remaining(mask)
		valid[mask] = true
		for i := range g.scenarios {
			if open(c, i) {
				valid[mask] = false
				break
			}
		}
	}
	for mask, ok := range valid {
		if !ok {
			continue
		}
		minimal := true
		for b := range cut {
			if mask&(1<<b) != 0 && valid[mask&^(1<<b)] {
				minimal = false
				break
			}
		}
		if !minimal {
			continue
		}
		hide := map[string]bool{}
		for b, k := range cut {
			if mask&(1<<b) != 0 {
				hide[names[k]] = true
			}
		}
		out.Options = append(out.Options, hideOption(g, players, hide, cost))
	}
	sort.SliceStable(out.Options, func(i, j int) bool {
		a, b := out.Options[i], out.Options[j]
		if a.Cost != b.Cost {
			return a.Cost < b.Cost
		}
		if a.PESAfter != b.PESAfter {
			return a.PESAfter < b.PESAfter
		}
		return strings.Join(a.Categories, ",") < strings.Join(b.Categories, ",")
	})
	if len(out.Options) > remediationOptions {
		out.Options = out.Options[:remediationOptions]
	}
	r.Limitations = append(r.Limitations, "Remediation options hide whole fact categories until no scenario reaches the threshold. Costs are policy assumptions, not measured effort, and PES after remediation holds coverage and identity decisions fixed.")
}

// hideOption describes hiding every fact in the named categories on every
// account: the score, vector and scenario support left, and each fact to hide
// with its cost. Own accounts are never hidden.
func hideOption(g *game, players []player, hide map[string]bool, cost func(player) float64) domain.RemediationOption {
	after := g.empty()
	for i, pl := range players {
		if pl.account || !hide[pl.category] {
			after.add(i)
		}
	}
	o := domain.RemediationOption{Categories: []string{}, PESAfter: round2(after.value()), Support: map[string]float64{}, Actions: []domain.RemediationStep{}}
	if g.pes10 {
		o.VectorAfter = after.vector().String()
	}
	for name := range hide {
		o.Categories = append(o.Categories, name)
	}
	sort.Strings(o.Categories)
	for i, id := range g.scenarioID {
		o.Support[id] = round4(after.support(i))
	}
	for _, pl := range players {
		if !pl.account && hide[pl.category] {
			o.Cost += cost(pl)
			o.Actions = append(o.Actions, domain.RemediationStep{ID: pl.id, CandidateID: pl.candidate, Category: pl.category, Value: pl.value, Source: pl.source, EvidenceIDs: pl.evidence, Cost: cost(pl)})
		}
	}
	sort.SliceStable(o.Actions, func(i, j int) bool {
		a, b := o.Actions[i], o.Actions[j]
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return a.ID < b.ID
	})
	o.Cost = round4(o.Cost)
	return o
}

// severityTargets are the PES 1.0 bands a staged plan can aim for. A target
// is met when the score falls below Below, the floor of the band above it.
var severityTargets = []struct {
	severity string
	below    float64
}{{"High", 9}, {"Medium", 7}, {"Low", 4}}

// stagedTargets finds, for each PES 1.0 band below the current score, the
// cheapest set of categories to hide so the score falls into that band or
// lower. Closing every scenario can mean hiding most of a rich profile; a
// band is a smaller first step. The search is exact over the categories that
// hold a fact, and every target is reachable, because hiding every story
// fact leaves a score of 0.0. ok is false when there are too many categories
// to enumerate.
func stagedTargets(g *game, players []player, all *coalition, cost func(player) float64) (targets []domain.RemediationTarget, ok bool) {
	current := all.value()
	var goals []int
	for i, t := range severityTargets {
		if current >= t.below-1e-9 {
			goals = append(goals, i)
		}
	}
	if len(goals) == 0 {
		return nil, true
	}
	names := make([]string, len(g.categories))
	for name, k := range g.categories {
		names[k] = name
	}
	var cats []int
	for k := range names {
		if all.count[k] > 0 {
			cats = append(cats, k)
		}
	}
	if len(cats) > cutLimit {
		return nil, false
	}
	sort.Slice(cats, func(i, j int) bool { return names[cats[i]] < names[cats[j]] })
	bit := make([]int, len(names))
	pos := map[int]int{}
	catCost := make([]float64, len(cats))
	for b, k := range cats {
		bit[k] = 1 << b
		pos[k] = b
	}
	for _, pl := range players {
		if k, in := g.categories[pl.category]; in && !pl.account && bit[k] != 0 {
			catCost[pos[k]] += cost(pl)
		}
	}
	type pick struct {
		mask        int
		cost, after float64
		found       bool
	}
	best := make([]pick, len(goals))
	for mask := 0; mask < 1<<len(cats); mask++ {
		c := g.empty()
		for i, pl := range players {
			if k, in := g.categories[pl.category]; pl.account || !in || bit[k]&mask == 0 {
				c.add(i)
			}
		}
		after := c.value()
		spent := 0.0
		for b := range cats {
			if mask&(1<<b) != 0 {
				spent += catCost[b]
			}
		}
		for gi, ti := range goals {
			if after >= severityTargets[ti].below-1e-9 {
				continue
			}
			p := best[gi]
			better := !p.found || spent < p.cost-1e-9
			if p.found && math.Abs(spent-p.cost) <= 1e-9 {
				better = after < p.after-1e-9 || math.Abs(after-p.after) <= 1e-9 && popcount(mask) < popcount(p.mask)
			}
			if better {
				best[gi] = pick{mask: mask, cost: spent, after: after, found: true}
			}
		}
	}
	for gi, ti := range goals {
		if !best[gi].found {
			continue
		}
		hide := map[string]bool{}
		for b, k := range cats {
			if best[gi].mask&(1<<b) != 0 {
				hide[names[k]] = true
			}
		}
		t := severityTargets[ti]
		targets = append(targets, domain.RemediationTarget{Severity: t.severity, Below: t.below, Option: hideOption(g, players, hide, cost)})
	}
	return targets, true
}
