package scenario

import (
	"context"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/report"
)

// Narrate adapts a report's narration seeds, runs the local model, and
// returns narratives keyed by scenario id in the report's own type, plus the
// trace. On any failure the map is empty and the report renders without
// narratives.
func Narrate(ctx context.Context, cfg Config, in report.Input) (map[string]report.Narrative, Trace) {
	subject, seeds, factSeeds := report.NarrationSeeds(in)
	scenarios := make([]Scenario, 0, len(seeds))
	for _, s := range seeds {
		scenarios = append(scenarios, Scenario{ID: s.ID, Name: s.Name, Met: s.Met, Missing: s.Missing, MetCategories: s.MetCategories})
	}
	facts := make([]Fact, 0, len(factSeeds))
	for _, f := range factSeeds {
		facts = append(facts, Fact{Category: f.Category, Label: f.Label, Value: f.Value, Account: f.Account, Where: f.Where, Quote: f.Quote, Use: f.Use})
	}
	raw, trace := Generate(ctx, cfg, subject, scenarios, facts)
	out := make(map[string]report.Narrative, len(raw))
	for id, n := range raw {
		out[id] = report.Narrative{Summary: n.Summary, PersonalizedExample: n.PersonalizedExample, WhyBelievable: n.WhyBelievable, AttackerExamples: n.AttackerExamples, Mitigations: n.Mitigations, FactsUsed: n.FactsUsed, OperatorView: n.OperatorView, Playbook: n.Playbook, Likelihood: n.Likelihood}
	}
	return out, trace
}
