package scoring

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/clues"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
)

var Names = []string{"discoverability", "linkability", "contactability", "context_richness", "scenario_support"}

func Validate(p domain.Policy) error {
	if p.Version == "" || !evidence.Unit(p.AcceptThreshold) || !evidence.Unit(p.ReviewThreshold) || p.ReviewThreshold >= p.AcceptThreshold || !evidence.Unit(p.MinimumCoverage) || p.MinimumCoverage == 0 {
		return fmt.Errorf("invalid policy identity thresholds or coverage")
	}
	for _, prefix := range p.CoverageExcludes {
		if strings.TrimSpace(prefix) == "" {
			return fmt.Errorf("coverage_excludes entries must be non-empty source prefixes")
		}
	}
	if !evidence.Unit(p.ConfirmedLinkConfidence) {
		return fmt.Errorf("confirmed_link_confidence must be between 0 and 1")
	}
	switch p.Formula {
	case "":
		if len(p.Weights) != len(Names) {
			return fmt.Errorf("policy requires exactly five dimension weights")
		}
		total := 0.0
		for _, n := range Names {
			v, ok := p.Weights[n]
			if !ok || !evidence.Unit(v) {
				return fmt.Errorf("invalid weight %s", n)
			}
			total += v
		}
		if total == 0 {
			return fmt.Errorf("weights must have a positive sum")
		}
	case domain.FormulaPES10Draft:
		// The constants belong to the spec version, so weights would be
		// silently ignored; refuse them instead.
		if len(p.Weights) > 0 {
			return fmt.Errorf("formula %s takes no weights", p.Formula)
		}
	default:
		return fmt.Errorf("unknown scoring formula %q", p.Formula)
	}
	if len(p.ContactTypes) == 0 || len(p.ContextTypes) == 0 || len(p.Scenarios) == 0 {
		return fmt.Errorf("policy requires contact types, context types and scenarios")
	}
	groups := [][]string{p.ContactTypes, p.ContextTypes}
	known := map[string]bool{ChannelToken: true}
	for _, t := range append(append([]string(nil), p.ContactTypes...), p.ContextTypes...) {
		known[t] = true
	}
	for id, requirements := range p.Scenarios {
		if id == "" || len(requirements) == 0 {
			return fmt.Errorf("empty scenario")
		}
		// A prerequisite that names nothing the collector emits would leave
		// the theme permanently closed, so it is a policy error, not a
		// quietly unmet requirement.
		for _, t := range requirements {
			if !known[t] {
				return fmt.Errorf("scenario %q needs %q, which is not a contact type, context type or %q", id, t, ChannelToken)
			}
		}
		groups = append(groups, requirements)
	}
	if d := p.DerivedClues; d != nil {
		if len(d.Scopes) == 0 || len(d.Kinds) == 0 {
			return fmt.Errorf("derived_clues requires scopes and kinds")
		}
		for _, s := range d.Scopes {
			// Page scope describes the page's setting, not the subject.
			if s != clues.ScopeProfile && s != clues.ScopeNearName {
				return fmt.Errorf("derived_clues scope %q is not attributed to the subject", s)
			}
		}
		categories := map[string]bool{}
		for _, t := range append(append([]string(nil), p.ContactTypes...), p.ContextTypes...) {
			categories[t] = true
		}
		if ck := d.CommonKnowledge; ck != nil && (ck.Encyclopedia < 0 || ck.Press < 0 || ck.Encyclopedia == 0 && ck.Press == 0) {
			return fmt.Errorf("derived_clues common_knowledge needs a positive encyclopedia or press count and no negative one")
		}
		for kind, category := range d.Kinds {
			if kind == "" || !categories[category] {
				return fmt.Errorf("derived clue kind %q must map to a contact or context type", kind)
			}
		}
	}
	if rp := p.Remediation; rp != nil {
		if !(rp.ScenarioThreshold > 0 && rp.ScenarioThreshold <= 1) || !(rp.DefaultCost > 0) || math.IsInf(rp.DefaultCost, 0) {
			return fmt.Errorf("remediation requires a scenario threshold in (0, 1] and a positive default cost")
		}
		for category, cost := range rp.Costs {
			if category == "" || !(cost > 0) || math.IsInf(cost, 0) {
				return fmt.Errorf("remediation cost for %q must be positive", category)
			}
		}
	}
	for _, group := range groups {
		seen := map[string]bool{}
		for _, s := range group {
			if s == "" || seen[s] {
				return fmt.Errorf("empty or duplicate policy type")
			}
			seen[s] = true
		}
	}
	return nil
}

func Calculate(c domain.Case, p domain.Policy) (domain.Report, error) {
	if err := Validate(p); err != nil {
		return domain.Report{}, err
	}
	var err error
	c, err = evidence.Normalize(c)
	if err != nil {
		return domain.Report{}, err
	}
	r := domain.Report{Target: c.Target, PolicyVersion: p.Version, MinimumCoverage: p.MinimumCoverage, Status: "INSUFFICIENT_EVIDENCE", Dimensions: map[string]domain.Dimension{}, IdentityStates: map[string]string{}, ExcludedIDs: []string{}, Scenarios: []domain.Scenario{}, Limitations: []string{"Experimental exposure index, not human phishing probability.", "Identity confidence and discoverability are supplied heuristic annotations, not calibrated probabilities.", "Coverage describes declared sources only; inferred and unresolved facts are excluded."}}
	inputJSON, err := json.Marshal(c)
	if err != nil {
		return domain.Report{}, err
	}
	policyJSON, err := json.Marshal(p)
	if err != nil {
		return domain.Report{}, err
	}
	r.SchemaVersion = "1"
	r.EngineVersion = "0.3.0"
	if c.Search != nil {
		r.Limitations = append(r.Limitations, c.Search.Scope, "Collector annotations are experimental heuristics. Profile fields are public self-descriptions, not independently verified facts.")
	}
	r.InputSHA256 = fmt.Sprintf("%x", sha256.Sum256(inputJSON))
	r.PolicySHA256 = fmt.Sprintf("%x", sha256.Sum256(policyJSON))
	confidence := map[string]float64{}
	raised := 0
	for _, v := range c.Candidates {
		r.IdentityStates[v.ID] = identity.Resolve(v, p)
		confidence[v.ID] = v.Confidence
		// A reviewer's confirmation links the account to the subject even
		// when the collector found no match to compute confidence from.
		if v.Decision == "CONFIRM" && r.IdentityStates[v.ID] == "ACCEPTED" && v.Confidence < p.ConfirmedLinkConfidence {
			confidence[v.ID] = p.ConfirmedLinkConfidence
			raised++
		}
	}
	if raised > 0 {
		r.Limitations = append(r.Limitations, fmt.Sprintf("%d reviewer-confirmed identities use candidate confidence %.2f for linkability instead of the lower collector confidence.", raised, p.ConfirmedLinkConfidence))
	}
	counted := 0
	for _, v := range c.Coverage {
		done := v.Status == "SUCCESS" || v.Status == "EMPTY"
		if excludedSource(v.Source, p.CoverageExcludes) {
			if r.ExcludedCoverage == nil {
				r.ExcludedCoverage = &domain.CoverageCount{}
			}
			r.ExcludedCoverage.Total++
			if done {
				r.ExcludedCoverage.Completed++
			}
			continue
		}
		counted++
		if done {
			r.Coverage++
		}
	}
	if counted > 0 {
		r.Coverage /= float64(counted)
	}
	if x := r.ExcludedCoverage; x != nil && x.Completed < x.Total {
		r.Limitations = append(r.Limitations, fmt.Sprintf("%d of %d result-page reads did not complete (blocked, failed or not checked); they are outside the coverage gate, and facts on those pages are missing, so PES may understate exposure.", x.Total-x.Completed, x.Total))
	}
	// Divergent values for single-valued fields require review before scoring
	// under the experimental formula. PES 1.0 counts which categories are
	// public, and two employers on one profile (a job history, a second role)
	// still show that a workplace is public, so it keeps both: dropping them
	// would let an added fact lower the score.
	pes10 := p.Formula == domain.FormulaPES10Draft
	conflicts := map[string]map[string]bool{}
	for _, e := range c.Evidence {
		if e.Status == "OBSERVED" && r.IdentityStates[e.CandidateID] == "ACCEPTED" && (e.Type == "workplace" || e.Type == "role") {
			key := e.CandidateID + ":" + e.Type
			if conflicts[key] == nil {
				conflicts[key] = map[string]bool{}
			}
			conflicts[key][e.Value] = true
		}
	}
	byType := map[string][]string{}
	all := []string{}
	players := []player{}
	answers := domain.FactDecisions(c)
	d, l := 0.0, 0.0
	for _, e := range c.Evidence {
		metadataOnly := e.Type == "search_title" || e.Type == "search_snippet" || e.Type == "indexed_url" || e.Type == "page_title" || e.Type == "page_description" || e.Type == "profile_description" || e.Type == "page_text" || e.Type == "page_links"
		metadataOnly = metadataOnly || e.Type == "profile_display_name" || e.Type == "profile_links"
		metadataOnly = metadataOnly || postPlatform(e.Type) && (strings.HasSuffix(e.Type, "_post") || strings.HasSuffix(e.Type, "_collection"))
		// Contacts seen near the name on a page are review clues, not scored facts.
		metadataOnly = metadataOnly || e.Type == "page_email" || e.Type == "page_account"
		notMine := answers[domain.FactKey(e.Type, e.Value)] == "NOT_MINE"
		if notMine && !metadataOnly && e.Status == "OBSERVED" && r.IdentityStates[e.CandidateID] == "ACCEPTED" {
			r.HeldFacts = append(r.HeldFacts, domain.HeldFact{CandidateID: e.CandidateID, Category: e.Type, Value: e.Value, EvidenceIDs: []string{e.ID}, Reason: "not_mine"})
		}
		if notMine || metadataOnly || e.Type == "person_jsonld" || e.SupersededBy != "" || !evidence.Informative(e.Value) || e.Status != "OBSERVED" || e.Confidence == 0 || r.IdentityStates[e.CandidateID] != "ACCEPTED" || !pes10 && len(conflicts[e.CandidateID+":"+e.Type]) > 1 {
			r.ExcludedIDs = append(r.ExcludedIDs, e.ID)
			continue
		}
		all = append(all, e.ID)
		byType[e.Type] = append(byType[e.Type], e.ID)
		players = append(players, player{id: e.ID, candidate: e.CandidateID, category: e.Type, value: e.Value, source: "observed", evidence: []string{e.ID}, observed: true, disc: e.Discoverability * e.Confidence, link: confidence[e.CandidateID] * e.Confidence, generic: e.Type == "email" && clues.GenericMailbox(e.Value)})
		d += e.Discoverability * e.Confidence
		l += confidence[e.CandidateID] * e.Confidence
	}
	if len(all) > 0 {
		d /= float64(len(all))
		l /= float64(len(all))
	}
	if pes10 {
		divergent := 0
		for _, values := range conflicts {
			if len(values) > 1 {
				divergent++
			}
		}
		if divergent > 0 {
			r.Limitations = append(r.Limitations, fmt.Sprintf("%d workplace or role field(s) carry more than one value on one account, such as a job history; PES 1.0 counts each, because any of them can carry a pretext. Review which one is current.", divergent))
		}
	}
	r.Dimensions[Names[0]] = domain.Dimension{Value: d, EvidenceIDs: all, Explanation: "Mean discoverability annotation multiplied by evidence confidence across eligible distinct facts."}
	r.Dimensions[Names[1]] = domain.Dimension{Value: l, EvidenceIDs: all, Explanation: "Experimental linkage proxy: mean candidate confidence multiplied by evidence confidence. Not calibrated cross-platform linkage probability."}
	if p.DerivedClues != nil {
		r.PublishedOn = publishedOn(c, r.IdentityStates, p.DerivedClues.CommonKnowledge)
		addDerived(&r, c, p, byType)
		for _, f := range r.DerivedFacts {
			players = append(players, player{id: "clue:" + f.CandidateID + ":" + f.Kind + ":" + f.Value, candidate: f.CandidateID, category: f.Category, value: f.Value, source: "derived", evidence: f.EvidenceIDs})
		}
	}
	contact := []string{}
	contextIDs := []string{}
	contextCount := 0
	for _, t := range p.ContactTypes {
		contact = append(contact, byType[t]...)
	}
	for _, t := range p.ContextTypes {
		if len(byType[t]) > 0 {
			contextCount++
			contextIDs = append(contextIDs, byType[t]...)
		}
	}
	cv := 0.0
	if len(contact) > 0 {
		cv = 1
	}
	r.Dimensions[Names[2]] = domain.Dimension{Value: cv, EvidenceIDs: contact, Explanation: "One if at least one eligible public contact fact exists; otherwise zero within the observed profile."}
	r.Dimensions[Names[3]] = domain.Dimension{Value: float64(contextCount) / float64(len(p.ContextTypes)), EvidenceIDs: contextIDs, Explanation: "Fraction of configured context categories with eligible observed evidence."}
	scenarioIDs := []string{}
	for id := range p.Scenarios {
		scenarioIDs = append(scenarioIDs, id)
	}
	sort.Strings(scenarioIDs)
	// Under PES 1.0 a confirmed own account on a platform with direct
	// messages is a way to reach the subject: it sets CC:P, so it also meets
	// the channel prerequisite, or a scenario would count as closed while a
	// stranger can still send the message.
	var accounts []player
	dm := false
	if pes10 {
		accounts = accountPlayers(c, r.IdentityStates)
		for _, a := range accounts {
			dm = dm || a.messaging
		}
	}
	best := domain.Dimension{EvidenceIDs: []string{}, Explanation: "Maximum fraction of satisfied story prerequisites among configured scenario classes; the message channel must also be open. Partial support does not establish feasibility."}
	for _, id := range scenarioIDs {
		s := domain.Scenario{ID: id, Met: []string{}, Missing: []string{}, EvidenceIDs: []string{}}
		metStory, totalStory, channelMet := 0, 0, false
		for _, t := range p.Scenarios[id] {
			if t == ChannelToken {
				// The channel prerequisite is met by any public contact
				// channel; list the ones present, or the channel as missing.
				for _, contact := range p.ContactTypes {
					if len(byType[contact]) > 0 {
						channelMet = true
						s.Met = append(s.Met, contact)
						s.EvidenceIDs = append(s.EvidenceIDs, byType[contact]...)
					}
				}
				if dm {
					channelMet = true
					s.Met = append(s.Met, DirectMessageCategory)
				}
				if !channelMet {
					s.Missing = append(s.Missing, t)
				}
				continue
			}
			totalStory++
			if len(byType[t]) == 0 {
				s.Missing = append(s.Missing, t)
			} else {
				metStory++
				s.Met = append(s.Met, t)
				s.EvidenceIDs = append(s.EvidenceIDs, byType[t]...)
			}
		}
		s.Support = scenarioSupport(metStory, totalStory, channelMet)
		if s.Support > best.Value {
			best.Value = s.Support
			best.EvidenceIDs = s.EvidenceIDs
		}
		r.Scenarios = append(r.Scenarios, s)
	}
	r.Dimensions[Names[4]] = best
	r.ScoredIDs = all
	// An accepted profile whose only facts are clues read from its own text
	// is still exposed; its discoverability and linkability stay zero.
	scorable := len(all) > 0 || len(r.DerivedFacts) > 0
	if scorable && pes10 {
		// PES 1.0 never falls when a fact is added, so a search where some
		// sources failed yields a lower bound rather than no score: a source
		// that did not answer can only have hidden more facts.
		if r.Coverage < p.MinimumCoverage {
			r.Limitations = append(r.Limitations, fmt.Sprintf("Only %.0f%% of the declared sources completed (the policy expects %.0f%%), so this score is a lower bound: the sources that did not complete may hold more facts.", r.Coverage*100, p.MinimumCoverage*100))
		}
		r.EngineVersion = "0.4.0"
		players = append(players, accounts...)
		score10(&r, p, players, best.EvidenceIDs)
		attribute(&r, c, p, players)
		if p.Remediation != nil {
			remediate(&r, p, players)
		}
	} else if scorable && !pes10 && r.Coverage >= p.MinimumCoverage {
		total, weight := 0.0, 0.0
		for _, n := range Names {
			total += r.Dimensions[n].Value * p.Weights[n]
			weight += p.Weights[n]
		}
		pes := math.Round(total/weight*10000) / 100
		r.PES = &pes
		r.Status = "EXPERIMENTAL"
		attribute(&r, c, p, players)
		if p.Remediation != nil {
			remediate(&r, p, players)
		}
	}
	return r, nil
}

func excludedSource(source string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(source, prefix) {
			return true
		}
	}
	return false
}

// addDerived counts rule-derived clues of accepted identities toward contact
// and context categories. A clue's evidence IDs point at the discovery text it
// was read from, which stays excluded as a fact of its own.
func addDerived(r *domain.Report, c domain.Case, p domain.Policy, byType map[string][]string) {
	scopes := map[string]bool{}
	for _, s := range p.DerivedClues.Scopes {
		scopes[s] = true
	}
	seen := map[[2]string]bool{}
	// The same value is often read from several pages or several snippets of
	// one page. Count it once per identity and keep every source that showed
	// it, so facts, attributions and remediation actions are not duplicated.
	index := map[[3]string]int{}
	held := map[[3]string]int{}
	answers := domain.FactDecisions(c)
	contact := map[string]bool{}
	for _, t := range p.ContactTypes {
		contact[t] = true
	}
	year := collectionYear(c)
	published := func(string) ([]string, []string) { return nil, nil }
	if p.DerivedClues.CommonKnowledge != nil {
		published = publications(c)
	}
	for _, cl := range append(clues.Extract(c), captionClues(c)...) {
		category, ok := p.DerivedClues.Kinds[cl.Kind]
		if !ok || !scopes[cl.Scope] || r.IdentityStates[cl.CandidateID] != "ACCEPTED" || !evidence.Informative(cl.Value) {
			continue
		}
		answer := answers[domain.FactKey(category, cl.Value)]
		reason := ""
		var outlets []string
		widely := false
		if !contact[category] {
			enc, press := published(cl.Value)
			outlets, widely = common(p.DerivedClues.CommonKnowledge, enc, press)
		}
		switch {
		case answer == "NOT_MINE":
			reason = "not_mine"
		case contact[category] && cl.Scope != clues.ScopeProfile && answer != "MINE":
			// A number or address seen next to the name on someone else's
			// page may be theirs; only the subject can say.
			reason = "needs_confirmation"
		case stale(cl.Value, year, p.DerivedClues.StaleAfterYears[category]) || postStale(cl.PublishedAt, year, p.DerivedClues.StaleAfterYears[category]):
			reason = "stale"
		case widely:
			// Everyone can read it, so a message that mentions it sounds no
			// more like it comes from someone close.
			reason = "common_knowledge"
		}
		if reason != "" {
			key := [3]string{cl.CandidateID, category, domain.FactKey(category, cl.Value)}
			if i, ok := held[key]; ok {
				r.HeldFacts[i].EvidenceIDs = mergeIDs(r.HeldFacts[i].EvidenceIDs, cl.EvidenceIDs)
				continue
			}
			held[key] = len(r.HeldFacts)
			r.HeldFacts = append(r.HeldFacts, domain.HeldFact{CandidateID: cl.CandidateID, Category: category, Value: cl.Value, Quote: cl.Quote, Scope: cl.Scope, EvidenceIDs: cl.EvidenceIDs, Reason: reason, Outlets: outlets})
			continue
		}
		for _, id := range cl.EvidenceIDs {
			if !seen[[2]string{category, id}] {
				seen[[2]string{category, id}] = true
				byType[category] = append(byType[category], id)
			}
		}
		key := [3]string{cl.CandidateID, cl.Kind, strings.ToLower(strings.TrimSpace(cl.Value))}
		if i, ok := index[key]; ok {
			r.DerivedFacts[i].EvidenceIDs = mergeIDs(r.DerivedFacts[i].EvidenceIDs, cl.EvidenceIDs)
			continue
		}
		index[key] = len(r.DerivedFacts)
		r.DerivedFacts = append(r.DerivedFacts, domain.DerivedFact{CandidateID: cl.CandidateID, Kind: cl.Kind, Category: category, Value: cl.Value, Quote: cl.Quote, Rule: cl.Rule, Scope: cl.Scope, EvidenceIDs: cl.EvidenceIDs})
	}
	if len(r.DerivedFacts) > 0 {
		r.Limitations = append(r.Limitations, fmt.Sprintf("%d rule-derived clues from accepted identities count toward contact, context and scenario categories; they are readings of profile text, not verified facts, and do not change discoverability or linkability.", len(r.DerivedFacts)))
	}
}

var yearPattern = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)

// stale reports whether a dated value, such as "TECHCOMFEST 2015", is older
// than after years at the collection year. Undated values never go stale.
func stale(value string, collected, after int) bool {
	if after <= 0 || collected == 0 {
		return false
	}
	latest := 0
	for _, m := range yearPattern.FindAllString(value, -1) {
		if y, err := strconv.Atoi(m); err == nil && y > latest && y <= collected {
			latest = y
		}
	}
	return latest > 0 && collected-latest > after
}

// postStale reports whether the post a detail was read from is older than
// after years at the collection year. A caption often names an event without a
// year; the post's own date is then the only age it has.
func postStale(published string, collected, after int) bool {
	if after <= 0 || collected == 0 || len(published) < 4 {
		return false
	}
	y, err := strconv.Atoi(published[:4])
	if err != nil || y < 2000 {
		return false
	}
	return collected-y > after
}

// collectionYear is the year of the latest source observation, so that age
// is measured from when the pages were read, and the same snapshot scores the
// same way in any later year.
func collectionYear(c domain.Case) int {
	latest := ""
	for _, e := range c.Evidence {
		for _, s := range e.Sources {
			if s.ObservedAt > latest {
				latest = s.ObservedAt
			}
		}
	}
	for _, rc := range c.Receipts {
		if rc.ObservedAt > latest {
			latest = rc.ObservedAt
		}
	}
	if len(latest) < 4 {
		return 0
	}
	y, err := strconv.Atoi(latest[:4])
	if err != nil {
		return 0
	}
	return y
}

// mergeIDs appends only evidence IDs that are not already present.
func mergeIDs(base, extra []string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	for _, id := range base {
		seen[id] = true
	}
	for _, id := range extra {
		if id != "" && !seen[id] {
			seen[id] = true
			base = append(base, id)
		}
	}
	return base
}
