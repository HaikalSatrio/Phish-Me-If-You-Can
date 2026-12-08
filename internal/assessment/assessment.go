package assessment

import (
	"net/url"
	"sort"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/graph"
	"golang.org/x/net/publicsuffix"
)

type Signal struct {
	Name        string   `json:"name"`
	Points      int      `json:"points"`
	EvidenceIDs []string `json:"evidence_ids"`
}
type Confidence struct {
	Method     string   `json:"method"`
	Score      int      `json:"score"`
	Level      string   `json:"level"`
	Basis      []Signal `json:"basis"`
	Limitation string   `json:"limitation"`
}
type ConfidenceEngine interface {
	Evaluate(domain.Case, graph.Graph) Confidence
}
type Heuristic struct{}
type Exposure struct {
	Kind        string   `json:"kind"`
	Detail      string   `json:"detail"`
	Remediation string   `json:"remediation"`
	EvidenceIDs []string `json:"evidence_ids"`
}
type Output struct {
	Version      string             `json:"version"`
	Profiles     []domain.Candidate `json:"profiles"`
	Confidence   Confidence         `json:"confidence"`
	Observed     []graph.Node       `json:"observed"`
	Inferred     []graph.Node       `json:"inferred"`
	Correlations []graph.Node       `json:"correlations"`
	Exposures    []Exposure         `json:"exposures"`
}

func sourceDomain(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(u.Hostname())
	if err != nil {
		return u.Hostname()
	}
	return domain
}

func (Heuristic) Evaluate(c domain.Case, g graph.Graph) Confidence {
	r := Confidence{Method: "identity-heuristic-v1", Level: "Insufficient", Basis: []Signal{}, Limitation: "Evidence agreement heuristic, not a probability or independent identity verification."}
	urls := map[string]string{}
	contradictions := false
	for _, p := range c.Candidates {
		if p.Decision == "CONFIRM" {
			urls[p.ID] = p.ProfileURL
			urls["account:"+p.ID] = p.ProfileURL
			contradictions = contradictions || len(p.Contradictions) > 0
		}
	}
	add := func(name string, points int, ids []string) {
		r.Score += points
		r.Basis = append(r.Basis, Signal{name, points, ids})
	}
	seenKinds := map[string]bool{}
	for _, n := range compactNodes(g.Nodes) {
		if n.Kind != "fact" || n.Status == "DERIVED" || len(n.EvidenceIDs) == 0 {
			continue
		}
		if n.Type == "name" || n.Type == "profile_display_name" {
			if len(strings.Fields(n.Label)) >= 2 && !seenKinds["name"] {
				add("Observed full name on a saved profile", 25, n.EvidenceIDs)
				seenKinds["name"] = true
			}
		}
		domains := map[string]bool{}
		for _, id := range n.Accounts {
			if host := sourceDomain(urls[id]); host != "" {
				domains[host] = true
			}
		}
		if len(domains) >= 2 {
			key, points := "shared-context", 15
			if n.Category == "identity" || n.Category == "contact" {
				key, points = "shared-identifier", 35
			}
			if !seenKinds[key] {
				add("Matching "+n.Category+" across independent saved websites", points, n.EvidenceIDs)
				seenKinds[key] = true
			}
		}
	}
	for _, p := range c.Candidates {
		if p.Decision != "CONFIRM" || p.LinkedFrom == "" {
			continue
		}
		for _, other := range c.Candidates {
			if other.Decision == "CONFIRM" && other.ProfileURL == p.LinkedFrom && sourceDomain(other.ProfileURL) != sourceDomain(p.ProfileURL) && !seenKinds["linked"] {
				var ids []string
				for _, e := range c.Evidence {
					if e.CandidateID == other.ID && (e.Type == "profile_links" || e.Type == "page_account") && strings.Contains(e.Value, p.ProfileURL) && e.Status == "OBSERVED" && e.SupersededBy == "" {
						ids = append(ids, e.ID)
					}
				}
				if len(ids) > 0 {
					add("Explicit source link between saved websites", 20, ids)
					seenKinds["linked"] = true
				}
			}
		}
	}
	if contradictions {
		add("Conflicting source information", -20, nil)
	}
	if r.Score < 0 {
		r.Score = 0
	}
	if r.Score > 95 {
		r.Score = 95
	}
	if r.Score >= 70 {
		r.Level = "High"
	} else if r.Score >= 40 {
		r.Level = "Moderate"
	} else if r.Score > 0 {
		r.Level = "Low"
	}
	return r
}

func Build(c domain.Case, g graph.Graph, engine ConfidenceEngine) Output {
	if engine == nil {
		engine = Heuristic{}
	}
	out := Output{Version: "consolidated-v1", Profiles: []domain.Candidate{}, Confidence: engine.Evaluate(c, g), Observed: []graph.Node{}, Inferred: []graph.Node{}, Correlations: []graph.Node{}, Exposures: []Exposure{}}
	for _, p := range c.Candidates {
		if p.Decision == "CONFIRM" {
			out.Profiles = append(out.Profiles, p)
		}
	}
	seen := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Kind != "fact" || len(n.EvidenceIDs) == 0 {
			continue
		}
		if n.Status == "DERIVED" && n.Scope == "page" {
			continue
		}
		if n.Status == "DERIVED" || n.Status != "OBSERVED" && n.Status != "ACCEPTED" {
			out.Inferred = append(out.Inferred, n)
			// A reading of free text is listed as an inference, but text that
			// sits next to the subject's own name or on their own profile
			// still states the fact in public: it counts as a disclosure.
			if n.Status == "DERIVED" && n.Scope != "near-name" && n.Scope != "profile" {
				continue
			}
		} else {
			out.Observed = append(out.Observed, n)
		}
		if len(n.Accounts) > 1 {
			out.Correlations = append(out.Correlations, n)
		}
		kind, detail, fix := "", "", ""
		switch n.Type {
		case "email", "phone", "page_email", "messaging_account":
			kind, detail, fix = "Public contact channel", "A contact channel is publicly associated with a saved profile.", "Limit contact visibility and use a separate public contact address."
		case "identifier", "birth_info":
			kind, detail, fix = "Public personal identifier", "Personal identifiers may make cross-site matching easier.", "Remove unnecessary identifiers from public profiles."
		case "location", "location_label", "public_event":
			kind, detail, fix = "Public location or routine", "Public location or event details may reveal activity patterns.", "Reduce location precision and review visibility of event details."
		}
		if kind != "" && !seen[kind] {
			seen[kind] = true
			out.Exposures = append(out.Exposures, Exposure{kind, detail, fix, n.EvidenceIDs})
		}
	}
	out.Observed = compactNodes(out.Observed)
	out.Inferred = compactNodes(out.Inferred)
	out.Correlations = []graph.Node{}
	for _, n := range out.Observed {
		if len(n.Accounts) > 1 {
			out.Correlations = append(out.Correlations, n)
		}
	}
	sort.SliceStable(out.Observed, func(i, j int) bool { return out.Observed[i].Category < out.Observed[j].Category })
	return out
}

func compactNodes(nodes []graph.Node) []graph.Node {
	out, positions := []graph.Node{}, map[string]int{}
	merge := func(a, b []string) []string {
		seen, result := map[string]bool{}, []string{}
		for _, value := range append(append([]string(nil), a...), b...) {
			if !seen[value] {
				seen[value] = true
				result = append(result, value)
			}
		}
		return result
	}
	for _, n := range nodes {
		key := n.Kind + "\x00" + n.Category + "\x00" + n.Status + "\x00" + strings.ToLower(strings.Join(strings.Fields(n.Label), " "))
		if position, ok := positions[key]; ok {
			old := &out[position]
			old.EvidenceIDs = merge(old.EvidenceIDs, n.EvidenceIDs)
			old.Sources = merge(old.Sources, n.Sources)
			old.Accounts = merge(old.Accounts, n.Accounts)
		} else {
			positions[key] = len(out)
			out = append(out, n)
		}
	}
	return out
}

type Scenario struct {
	Title       string   `json:"title"`
	Assessment  string   `json:"assessment"`
	Mitigation  string   `json:"mitigation"`
	EvidenceIDs []string `json:"evidence_ids"`
}
type ScenarioEngine interface{ Generate(Output) []Scenario }
type DefensiveScenarios struct{}

func (DefensiveScenarios) Generate(out Output) []Scenario {
	result := []Scenario{}
	for _, e := range out.Exposures {
		result = append(result, Scenario{Title: e.Kind + " exposure assessment", Assessment: e.Detail + " Review whether this disclosure is necessary and whether the account's visibility matches the owner's intent.", Mitigation: e.Remediation, EvidenceIDs: e.EvidenceIDs})
	}
	if len(out.Correlations) > 0 {
		n := out.Correlations[0]
		result = append(result, Scenario{Title: "Cross-profile linkability", Assessment: "Shared public information may allow saved profiles to be connected. This is a linkability assessment, not proof that an account is compromised.", Mitigation: "Review repeated identifiers and public links across accounts.", EvidenceIDs: n.EvidenceIDs})
	}
	return result
}
