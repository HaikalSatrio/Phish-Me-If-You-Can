// Package report renders a reviewed case as a self-contained HTML exposure
// report: confirmed accounts, exposed facts, the experimental PES and its
// Shapley breakdown, scenario mapping, remediation cuts and limitations.
package report

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"math"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
)

//go:embed template.html
var source string

var page = template.Must(template.New("report").Parse(source))

// Authorization is the operator's recorded basis for the search, copied
// from the audit record the UI stores beside each snapshot.
type Authorization struct {
	Basis string
	Scope string
	Rules string
	At    string
}

type Input struct {
	ID            string
	Demo          bool
	Case          domain.Case
	Report        domain.Report
	Policy        domain.Policy
	Authorization *Authorization
	GeneratedAt   time.Time
	// Narratives are optional local-model assessments per open scenario id.
	Narratives map[string]Narrative
	// NarrativeModel names the local model, shown with the narratives.
	NarrativeModel string
}

// Narrative is an assessment-level description of one open scenario, produced
// by an optional local model. It is grounded in the report's own facts.
type Narrative struct {
	Summary          string
	AttackerExamples []string
	Mitigations      []string
	FactsUsed        []string
}

var categories = map[string]string{
	"name": "Name", "username": "Username", "profile_display_name": "Display name",
	"alias": "Alias", "email": "Email", "page_email": "Email on page", "phone": "Phone",
	"page_account": "Linked account", "website": "Website", "role": "Role",
	"education": "Education", "employment": "Employment", "occupation": "Occupation",
	"membership": "Team / membership", "organization_label": "Organization",
	"public_office": "Public office", "location": "Location", "location_label": "Location",
	"event_label": "Event", "public_event": "Event", "hashtag": "Hashtag",
	"mention": "Account mention", "post": "Post", "hobby": "Hobby / interest",
	"workplace": "Workplace", "professional_relationship": "Professional relationship",
	"messaging_account": "Messaging account", "community": "Online community",
	"identifier": "ID number", "birth_info": "Birth details",
}

var scenarioNames = map[string][2]string{
	"work_related_request": {"Work-related request", "A message that poses as a colleague, client or employer."},
	"community_event":      {"Community event invite", "An invitation tied to a hobby, community or event."},
	"campus_request":       {"Campus request", "A message that poses as the campus, a lecturer or classmates."},
}

var dimensionNames = map[string][2]string{
	"discoverability":  {"Discoverability", "How easily the facts are found from the name alone."},
	"linkability":      {"Linkability", "How confidently the accounts tie back to the same person."},
	"contactability":   {"Contactability", "Whether a public channel exists to reach the person."},
	"context_richness": {"Context richness", "Share of context categories (work, study, hobbies, events) that are public."},
	"scenario_support": {"Scenario support", "Prerequisites met by the best-supported pretext."},
}

func category(c string) string {
	if v, ok := categories[c]; ok {
		return v
	}
	return strings.ReplaceAll(c, "_", " ")
}

func scenarioName(id string) (string, string) {
	if v, ok := scenarioNames[id]; ok {
		return v[0], v[1]
	}
	return strings.ReplaceAll(id, "_", " "), ""
}

func number(v float64, digits int) string {
	s := fmt.Sprintf("%.*f", digits, v)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func points(v float64) string {
	v = math.Round(v*10) / 10
	switch {
	case v > 0:
		return fmt.Sprintf("+%.1f", v)
	case v < 0:
		return fmt.Sprintf("−%.1f", -v)
	}
	return "0.0"
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func percent(v float64) int { return int(math.Round(v * 100)) }

// sourceURL returns the first public page the evidence was read from,
// skipping requests to the operator's own machine.
func sourceURL(ids []string, evidence map[string]domain.Evidence) string {
	for _, id := range ids {
		for _, src := range evidence[id].Sources {
			u, err := url.Parse(src.URL)
			if err != nil || u.Scheme != "http" && u.Scheme != "https" {
				continue
			}
			h := u.Hostname()
			if h == "localhost" || strings.HasSuffix(h, ".localhost") {
				continue
			}
			if ip := net.ParseIP(h); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
				continue
			}
			return src.URL
		}
	}
	return ""
}

// clean drops bidi and zero-width marks that some titles carry.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r == 0xFEFF:
			return -1
		}
		return r
	}, s))
}

func host(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

type account struct {
	Name, URL, Host, Points string
	score                   float64
}

type fact struct {
	Value, Account, Kind, Points, URL, Host string
}

type factGroup struct {
	Label string
	Facts []fact
}

type dimension struct {
	Label, Hint, Value, Weight string
	Percent                    int
}

type scenario struct {
	ID            string
	Name, Hint    string
	Open          bool
	Support       int
	Met, Missing  []string
	EvidenceCount int
	Narrative     *Narrative
}

type step struct {
	Value, Label string
	Where        []string
}

type option struct {
	Title, After, Cost string
	Summary            string
	Best               bool
	Steps              []step
	Places             int
	SupportAfter       []string
}

type view struct {
	ID, Subject, Generated, Policy, Engine, InputHash string
	Demo                                              bool
	Status, PES, PESNote, Coverage, MinimumCoverage   string
	Started, Updated                                  string
	Authorization                                     *Authorization
	Accounts                                          []account
	LeftOut                                           string
	FactCount                                         int
	Facts                                             []factGroup
	Dimensions                                        []dimension
	Scenarios                                         []scenario
	Threshold, OpenCount                              int
	Before                                            string
	Options                                           []option
	Limitations                                       []string
	NarrativeModel                                    string
	HasNarrative                                      bool
}

// accountNamer resolves a candidate id to a readable account name.
func accountNamer(cards map[string]identity.ReviewCard) func(string) string {
	return func(id string) string {
		c, ok := cards[id]
		switch {
		case !ok:
			return id
		case clean(c.Name) != "":
			return clean(c.Name)
		case clean(c.Title) != "":
			return clean(c.Title)
		case c.URL != "":
			return host(c.URL)
		}
		return id
	}
}

// ScenarioSeed and FactSeed are what a caller feeds a narrator: the open
// scenarios and the exposed facts, already labelled.
type ScenarioSeed struct {
	ID, Name     string
	Met, Missing []string
}

type FactSeed struct {
	Category, Label, Value, Account string
}

// NarrationSeeds returns the subject, the open scenarios and the scored
// facts, so a caller can ask a local model for scenario narratives without
// re-deriving labels. It returns no scenarios when nothing is open.
func NarrationSeeds(in Input) (subject string, scenarios []ScenarioSeed, facts []FactSeed) {
	r := in.Report
	subject = clean(in.Case.Target.Name)
	accepted := false
	for _, s := range r.IdentityStates {
		if s == "ACCEPTED" {
			accepted = true
		}
	}
	if r.PES == nil || !accepted {
		return subject, nil, nil
	}
	threshold := scenarioThreshold(in)
	for _, s := range r.Scenarios {
		if s.Support < threshold {
			continue
		}
		name, _ := scenarioName(s.ID)
		seed := ScenarioSeed{ID: s.ID, Name: name}
		for _, c := range s.Met {
			seed.Met = append(seed.Met, category(c))
		}
		for _, c := range s.Missing {
			seed.Missing = append(seed.Missing, category(c))
		}
		scenarios = append(scenarios, seed)
	}
	if len(scenarios) == 0 {
		return subject, nil, nil
	}
	name := accountNamer(cardMap(in.Case))
	if a := r.Attributions; a != nil {
		for _, f := range a.Facts {
			facts = append(facts, FactSeed{Category: f.Category, Label: category(f.Category), Value: clean(f.Value), Account: name(f.CandidateID)})
		}
	}
	return subject, scenarios, facts
}

func cardMap(c domain.Case) map[string]identity.ReviewCard {
	cards := map[string]identity.ReviewCard{}
	for _, x := range identity.Cards(c) {
		cards[x.CandidateID] = x
	}
	return cards
}

func scenarioThreshold(in Input) float64 {
	if in.Report.Remediation != nil {
		return in.Report.Remediation.Threshold
	}
	if in.Policy.Remediation != nil {
		return in.Policy.Remediation.ScenarioThreshold
	}
	return 0.5
}

// Render writes the report as one HTML document with inline styles and no
// scripts or remote resources, so it opens offline and prints cleanly.
func Render(w io.Writer, in Input) error {
	return page.Execute(w, build(in))
}

func build(in Input) view {
	r := in.Report
	v := view{
		ID:              in.ID,
		Subject:         clean(in.Case.Target.Name),
		Generated:       in.GeneratedAt.UTC().Format("2 Jan 2006 15:04 UTC"),
		Policy:          r.PolicyVersion,
		Engine:          r.EngineVersion,
		Demo:            in.Demo,
		Status:          r.Status,
		Coverage:        fmt.Sprintf("%d%%", percent(r.Coverage)),
		MinimumCoverage: fmt.Sprintf("%d%%", percent(r.MinimumCoverage)),
		Authorization:   in.Authorization,
		Limitations:     r.Limitations,
	}
	if len(r.InputSHA256) >= 12 {
		v.InputHash = r.InputSHA256[:12]
	}
	if s := in.Case.Search; s != nil {
		v.Started, v.Updated = s.StartedAt, s.UpdatedAt
	}

	cards := map[string]identity.ReviewCard{}
	order := []string{}
	for _, c := range identity.Cards(in.Case) {
		cards[c.CandidateID] = c
		order = append(order, c.CandidateID)
	}
	name := accountNamer(cards)
	accountPoints := map[string]float64{}
	if a := r.Attributions; a != nil {
		for _, x := range a.Accounts {
			accountPoints[x.ID] = x.Shapley
		}
	}
	accepted, rejected, unsure, pending := 0, 0, 0, 0
	for _, id := range order {
		switch {
		case r.IdentityStates[id] == "ACCEPTED":
			accepted++
			a := account{Name: name(id), URL: cards[id].URL, Host: host(cards[id].URL)}
			if p, ok := accountPoints[id]; ok {
				a.Points, a.score = points(p), p
			}
			v.Accounts = append(v.Accounts, a)
		case cards[id].Decision == "REJECT":
			rejected++
		case cards[id].Decision == "UNSURE":
			unsure++
		default:
			pending++
		}
	}
	sort.SliceStable(v.Accounts, func(i, j int) bool { return v.Accounts[i].score > v.Accounts[j].score })
	left := []string{}
	for _, x := range []struct {
		n    int
		word string
	}{{rejected, "rejected"}, {unsure, "marked unsure"}, {pending, "not reviewed"}} {
		if x.n > 0 {
			left = append(left, fmt.Sprintf("%d %s", x.n, x.word))
		}
	}
	v.LeftOut = strings.Join(left, ", ")

	if r.PES != nil {
		v.PES = number(*r.PES, 2)
		v.PESNote = "Experimental index from 0 to 100, not a probability that the person will be phished."
	} else {
		switch {
		case accepted == 0:
			v.PESNote = "No account is confirmed as the subject's, so nothing is scored."
		case r.Coverage < r.MinimumCoverage:
			v.PESNote = fmt.Sprintf("Only %s of the sources completed (the policy needs %s); search again before scoring.", v.Coverage, v.MinimumCoverage)
		default:
			v.PESNote = "The confirmed accounts have no scorable facts."
		}
	}

	evidence := map[string]domain.Evidence{}
	for _, e := range in.Case.Evidence {
		evidence[e.ID] = e
	}
	if a := r.Attributions; a != nil {
		groups := map[string]*factGroup{}
		labels := []string{}
		for _, f := range a.Facts {
			kind := "observed"
			if f.Source == "derived" {
				kind = "read from profile text"
			}
			item := fact{Value: clean(f.Value), Account: name(f.CandidateID), Kind: kind, Points: points(f.Shapley)}
			item.URL = sourceURL(f.EvidenceIDs, evidence)
			if item.URL == "" {
				// Search snippets cite the local search engine; the page
				// they describe is the account itself.
				item.URL, item.Kind = cards[f.CandidateID].URL, item.Kind+" in a search result"
			}
			item.Host = host(item.URL)
			label := category(f.Category)
			if groups[label] == nil {
				groups[label] = &factGroup{Label: label}
				labels = append(labels, label)
			}
			groups[label].Facts = append(groups[label].Facts, item)
			v.FactCount++
		}
		for _, l := range labels {
			v.Facts = append(v.Facts, *groups[l])
		}
	}

	for _, n := range scoring.Names {
		d, ok := r.Dimensions[n]
		if !ok {
			continue
		}
		label, hint := n, ""
		if x, ok := dimensionNames[n]; ok {
			label, hint = x[0], x[1]
		}
		v.Dimensions = append(v.Dimensions, dimension{Label: label, Hint: hint, Value: number(d.Value, 2), Percent: percent(d.Value), Weight: number(in.Policy.Weights[n], 2)})
	}

	threshold := scenarioThreshold(in)
	v.Threshold = percent(threshold)
	v.NarrativeModel = in.NarrativeModel
	if accepted > 0 {
		for _, s := range r.Scenarios {
			title, hint := scenarioName(s.ID)
			x := scenario{ID: s.ID, Name: title, Hint: hint, Open: s.Support >= threshold, Support: percent(s.Support), EvidenceCount: len(s.EvidenceIDs)}
			for _, c := range s.Met {
				x.Met = append(x.Met, category(c))
			}
			for _, c := range s.Missing {
				x.Missing = append(x.Missing, category(c))
			}
			if x.Open {
				v.OpenCount++
			}
			if n, ok := in.Narratives[s.ID]; ok && x.Open {
				copy := n
				x.Narrative = &copy
				v.HasNarrative = true
			}
			v.Scenarios = append(v.Scenarios, x)
		}
		sort.SliceStable(v.Scenarios, func(i, j int) bool { return v.Scenarios[i].Support > v.Scenarios[j].Support })
	}

	if m := r.Remediation; m != nil {
		v.Before = number(m.PESBefore, 1)
		for i, o := range m.Options {
			labels := []string{}
			for _, c := range o.Categories {
				labels = append(labels, category(c))
			}
			x := option{Title: "Hide " + strings.Join(labels, " + "), After: number(o.PESAfter, 1), Cost: number(o.Cost, 1), Best: i == 0, Places: len(o.Actions)}
			// The same value on several pages is one thing to hide.
			index := map[string]int{}
			for _, a := range o.Actions {
				key := a.Category + "|" + strings.ToLower(a.Value)
				k, ok := index[key]
				if !ok {
					k = len(x.Steps)
					index[key] = k
					x.Steps = append(x.Steps, step{Value: clean(a.Value), Label: category(a.Category)})
				}
				x.Steps[k].Where = append(x.Steps[k].Where, name(a.CandidateID))
			}
			x.Summary = plural(len(x.Steps), "fact") + " in " + plural(x.Places, "place")
			ids := []string{}
			for id := range o.Support {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				title, _ := scenarioName(id)
				x.SupportAfter = append(x.SupportAfter, fmt.Sprintf("%s %d%%", title, percent(o.Support[id])))
			}
			v.Options = append(v.Options, x)
		}
	}
	return v
}
