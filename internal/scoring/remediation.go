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
	cost := func(pl player) float64 {
		if v, ok := rp.Costs[pl.category]; ok {
			return v
		}
		return rp.DefaultCost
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
		after := remaining(mask)
		o := domain.RemediationOption{Categories: []string{}, PESAfter: round2(after.value()), Support: map[string]float64{}, Actions: []domain.RemediationStep{}}
		if g.pes10 {
			o.VectorAfter = after.vector().String()
		}
		for b, k := range cut {
			if mask&(1<<b) != 0 {
				o.Categories = append(o.Categories, names[k])
			}
		}
		for i, id := range g.scenarioID {
			o.Support[id] = round4(after.support(i))
		}
		for _, pl := range players {
			if !pl.account && hidden(pl, mask) {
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
		out.Options = append(out.Options, o)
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
