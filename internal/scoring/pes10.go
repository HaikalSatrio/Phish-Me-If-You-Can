package scoring

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/pagekind"
)

// PES 1.0 draft (docs/PES-1.0-DRAFT.md). Five base metrics are filled from
// the same eligible facts the experimental formula counts, then combined the
// way CVSS v3.1 combines impact and exploitability. The constants belong to
// the spec version, not to a policy file, so two reports with the same vector
// always have the same score. They are not calibrated yet (draft section 10).

// Metric codes, in vector order.
var Metrics10 = []string{"CC", "IL", "PC", "AL", "SR"}

var constants10 = map[string]map[string]float64{
	"CC": {"N": 0.20, "P": 0.62, "D": 0.85},
	"IL": {"S": 0.77, "M": 1.00},
	"PC": {"N": 0, "L": 0.22, "H": 0.56},
	"AL": {"N": 0, "O": 0.22, "R": 0.56},
	"SR": {"N": 0, "P": 0.22, "C": 0.56},
}

var levels10 = map[string]map[string]string{
	"CC": {"N": "None", "P": "Platform", "D": "Direct"},
	"IL": {"S": "Single", "M": "Multiple"},
	"PC": {"N": "None", "L": "Low", "H": "High"},
	"AL": {"N": "None", "O": "Organization", "R": "Named"},
	"SR": {"N": "None", "P": "Partial", "C": "Complete"},
}

// pretextGroups are the PC context categories; a group counts once however
// many of its categories are present.
var pretextGroups = [][]string{
	{"workplace", "education"},
	{"role"},
	{"hobby"},
	{"public_event"},
	{"professional_relationship", "personal_relationship"},
}

// Named people can be impersonated. The draft names professional
// relationships; personal ones (a friend, a sibling) are added because the
// personal_trust_request scenario rests on them.
var namedCategories = []string{"professional_relationship", "personal_relationship"}
var organizationCategories = []string{"workplace", "education"}

// directCategories are personal contact routes; a generic organization
// mailbox is not one (see player.generic).
var directCategories = map[string]bool{"email": true, "phone": true}

// accountCategory marks an account player: a confirmed own account that sets
// IL and, on a platform with direct messages, CC:P. It is never a policy
// category, so it opens no scenario and is never cut by remediation.
const accountCategory = "account"

// vector10 is a full set of base metric codes.
type vector10 map[string]string

func (v vector10) String() string {
	parts := []string{"PES:1.0-draft"}
	for _, m := range Metrics10 {
		parts = append(parts, m+":"+v[m])
	}
	return strings.Join(parts, "/")
}

// score is the base score: zero without story material, otherwise the
// rounded-up sum of the pretext and reach sub scores, capped at 10.
func (v vector10) score() float64 {
	pc, al, sr := constants10["PC"][v["PC"]], constants10["AL"][v["AL"]], constants10["SR"][v["SR"]]
	pss := 1 - (1-pc)*(1-al)*(1-sr)
	if pss <= 0 {
		return 0
	}
	reach := 4.60 * constants10["CC"][v["CC"]] * constants10["IL"][v["IL"]]
	return roundup(math.Min(6.42*pss+reach, 10))
}

// roundup is CVSS v3.1 Roundup: the smallest one-decimal number not below
// the input, computed on integers so 4.0000000001 from float error stays 4.0.
func roundup(x float64) float64 {
	i := int64(math.Round(x * 100000))
	if i%10000 == 0 {
		return float64(i) / 100000
	}
	return float64(i/10000+1) / 10
}

// Severity10 names a PES 1.0 score's category.
func Severity10(score float64) string {
	switch {
	case score <= 0:
		return "None"
	case score < 4:
		return "Low"
	case score < 7:
		return "Medium"
	case score < 9:
		return "High"
	}
	return "Critical"
}

// vector fills the base metrics from what the coalition holds.
func (c *coalition) vector() vector10 {
	v := vector10{"CC": "N", "IL": "S", "PC": "N", "AL": "N", "SR": "N"}
	switch {
	case c.direct > 0:
		v["CC"] = "D"
	case c.messaging > 0 || c.has("messaging_account"):
		v["CC"] = "P"
	}
	if len(c.domains) >= 2 {
		v["IL"] = "M"
	}
	groups := 0
	for _, g := range pretextGroups {
		if c.has(g...) {
			groups++
		}
	}
	switch {
	case groups >= 2:
		v["PC"] = "H"
	case groups == 1:
		v["PC"] = "L"
	}
	switch {
	case c.has(namedCategories...):
		v["AL"] = "R"
	case c.has(organizationCategories...):
		v["AL"] = "O"
	}
	best := 0.0
	for i := range c.g.scenarios {
		best = math.Max(best, c.support(i))
	}
	switch {
	case best >= 1-1e-9:
		v["SR"] = "C"
	case best >= 0.5-1e-9:
		v["SR"] = "P"
	}
	return v
}

// has reports whether any of the named policy categories holds a fact.
func (c *coalition) has(names ...string) bool {
	for _, n := range names {
		if k, ok := c.g.categories[n]; ok && c.count[k] > 0 {
			return true
		}
	}
	return false
}

// accountPlayers are the confirmed own accounts, one player each.
func accountPlayers(c domain.Case, states map[string]string) []player {
	var out []player
	for _, cand := range c.Candidates {
		if states[cand.ID] != "ACCEPTED" || !pagekind.Account(cand.ProfileURL) {
			continue
		}
		domainName := pagekind.RegisteredDomain(cand.ProfileURL)
		if domainName == "" {
			continue
		}
		label := cand.Label
		if label == "" {
			label = cand.ProfileURL
		}
		out = append(out, player{id: "account:" + cand.ID, candidate: cand.ID, category: accountCategory, value: label, source: "account", evidence: []string{}, account: true, messaging: pagekind.Messaging(cand.ProfileURL), domain: domainName})
	}
	return out
}

// score10 fills the PES 1.0 fields of a report whose eligible facts are the
// players. bestScenario carries the evidence of the best supported scenario.
func score10(r *domain.Report, p domain.Policy, players []player, bestScenario []string) {
	g := newGame(players, p)
	all := g.empty()
	for i := range players {
		all.add(i)
	}
	v := all.vector()
	pes := v.score()
	r.PES = &pes
	r.Vector = v.String()
	r.Severity = Severity10(pes)
	r.Status = "EXPERIMENTAL"
	r.Dimensions = map[string]domain.Dimension{}

	evidenceOf := func(keep func(player) bool) []string {
		ids := []string{}
		for _, pl := range players {
			if !pl.account && keep(pl) {
				ids = mergeIDs(ids, pl.evidence)
			}
		}
		return ids
	}
	accountsOf := func(keep func(player) bool) []string {
		ids := []string{}
		for _, pl := range players {
			if pl.account && keep(pl) {
				ids = append(ids, pl.candidate)
			}
		}
		sort.Strings(ids)
		return ids
	}
	in := func(names ...string) func(player) bool {
		return func(pl player) bool {
			for _, n := range names {
				if pl.category == n {
					return true
				}
			}
			return false
		}
	}
	metric := func(code string, evidence, accounts []string, explanation string) domain.Metric {
		return domain.Metric{Code: v[code], Level: levels10[code][v[code]], Constant: constants10[code][v[code]], EvidenceIDs: evidence, CandidateIDs: accounts, Explanation: explanation}
	}
	r.Metrics = map[string]domain.Metric{}

	switch v["CC"] {
	case "D":
		r.Metrics["CC"] = metric("CC", evidenceOf(func(pl player) bool { return pl.direct() }), nil, "A personal email address or phone number is public.")
	case "P":
		r.Metrics["CC"] = metric("CC", evidenceOf(in("messaging_account")), accountsOf(func(pl player) bool { return pl.messaging }), "Reachable through direct messages on a confirmed account, with no public personal email or number.")
	default:
		r.Metrics["CC"] = metric("CC", []string{}, nil, "No public contact route from the confirmed accounts.")
	}
	sites := map[string]bool{}
	for _, pl := range players {
		if pl.account {
			sites[pl.domain] = true
		}
	}
	r.Metrics["IL"] = metric("IL", []string{}, accountsOf(func(player) bool { return true }), fmt.Sprintf("Confirmed own accounts are on %d site(s); pages that only mention the subject do not count.", len(sites)))
	pretext := []string{}
	for _, group := range pretextGroups {
		pretext = append(pretext, group...)
	}
	r.Metrics["PC"] = metric("PC", evidenceOf(in(pretext...)), nil, "Context categories present among affiliation, role, interest, activity and relationship: none is N, one is L, two or more is H.")
	switch v["AL"] {
	case "R":
		r.Metrics["AL"] = metric("AL", evidenceOf(in(namedCategories...)), nil, "A person close to the subject is named, so a scammer can pose as them.")
	case "O":
		r.Metrics["AL"] = metric("AL", evidenceOf(in(organizationCategories...)), nil, "The subject's workplace or school is known, so a scammer can pose as it.")
	default:
		r.Metrics["AL"] = metric("AL", []string{}, nil, "No institution or person to pose as.")
	}
	if bestScenario == nil {
		bestScenario = []string{}
	}
	if v["SR"] == "N" {
		bestScenario = []string{}
	}
	r.Metrics["SR"] = metric("SR", bestScenario, nil, "The best supported scam scenario: under half its prerequisites is N, at least half is P, all of them is C.")
	r.Limitations = append(r.Limitations, "PES 1.0 is a draft: its constants imitate CVSS and are not calibrated against human raters. Freshness and target value are not filled.")
}
