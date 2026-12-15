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
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/pagekind"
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
	ScoreHistory  string
	OmitScenarios bool
	Embedded      bool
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
	Summary string `json:"summary"`
	// PersonalizedExample is one coherent, third-person attack story built
	// from the subject's real facts. It is an illustration for awareness, not
	// a message that can be sent.
	PersonalizedExample string `json:"personalized_example"`
	// WhyBelievable explains which exact facts make the story coherent.
	WhyBelievable    string   `json:"why_believable"`
	AttackerExamples []string `json:"attacker_examples,omitempty"`
	Mitigations      []string `json:"mitigations,omitempty"`
	FactsUsed        []string `json:"facts_used,omitempty"`
	// OperatorView is how an attacker would read this footprint during
	// reconnaissance: what it reveals and why this person is worth the effort.
	OperatorView string `json:"operator_view,omitempty"`
	// Playbook is the ordered sequence of moves the attacker would run.
	Playbook []string `json:"playbook,omitempty"`
	// Likelihood states why the attempt would very likely work and the single
	// condition that would stop it.
	Likelihood string `json:"likelihood,omitempty"`
}

var categories = map[string]string{
	"name": "Name", "username": "Username", "profile_display_name": "Display name",
	"alias": "Alias", "email": "Email", "page_email": "Email on page", "phone": "Phone",
	"account":      "Confirmed account (reach and linkage)",
	"page_account": "Linked account", "website": "Website", "role": "Role",
	"education": "Education", "employment": "Employment", "occupation": "Occupation",
	"membership": "Team / membership", "organization_label": "Organization",
	"public_office": "Public office", "location": "Location", "location_label": "Location",
	"place_visited": "Place in a post",
	"event_label":   "Event", "public_event": "Event", "hashtag": "Hashtag",
	"mention": "Account mention", "post": "Post", "hobby": "Hobby / interest",
	"workplace": "Workplace", "professional_relationship": "Professional relationship",
	"personal_relationship": "Personal relationship",
	"messaging_account":     "Messaging account", "community": "Online community",
	"identifier": "ID number", "birth_info": "Birth details",
	"channel":        "A way to reach you",
	"direct_message": "Direct messages on a confirmed account",
}

var scenarioNames = map[string][2]string{
	"work_related_request":   {"Work-related request", "A message that poses as a colleague, client or employer."},
	"personal_trust_request": {"Message from someone close", "A message that poses as a close friend or family member."},
	"community_event":        {"Community event invite", "An invitation tied to a hobby, community or event."},
	"campus_request":         {"Campus request", "A message that poses as the campus, a lecturer or classmates."},
	"marketplace_request":    {"Marketplace deal", "A message that poses as a buyer or seller with a fake order or transfer proof."},
	"courier_parcel":         {"Courier or parcel problem", "A message that poses as a courier holding a parcel that needs a fee."},
	"job_recruiter":          {"Job vacancy or recruiter", "A message that poses as a recruiter with a vacancy or interview."},
	"account_security":       {"Account security or OTP", "A message that poses as a platform or bank asking for a code or verification."},
	"it_helpdesk":            {"IT helpdesk", "A message that poses as the workplace IT team asking for a password or a remote install."},
	"reunion_alumni":         {"Alumni reunion", "A message that poses as the alumni office or an old classmate."},
}

var metricNames = map[string][2]string{
	"CC": {"Contact channel", "Can a message reach the person: none, a platform's direct messages, or a personal email or number."},
	"IL": {"Identity linkage", "Whether the person's own accounts span one site or several."},
	"PC": {"Pretext context", "How many kinds of story material are public: affiliation, role, interest, activity, relationship."},
	"AL": {"Authority leverage", "Whether a scammer can pose as the person's organization or as someone they know by name."},
	"SR": {"Scenario readiness", "How complete the best supported scam scenario is."},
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

// keyFacts lists the concrete public values behind one scenario, so the
// reader can see why a pretext is open without decoding category chips.
func keyFacts(s domain.Scenario, a *domain.Attributions) []string {
	if a == nil {
		return nil
	}
	met := map[string]bool{}
	for _, c := range s.Met {
		met[c] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, f := range a.Facts {
		value := clean(f.Value)
		if !met[f.Category] || value == "" {
			continue
		}
		key := f.Category + "|" + factGroupKey(f.Category, value)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value+" ("+category(f.Category)+")")
		if len(out) == 6 {
			break
		}
	}
	return out
}

// cutOption renders one remediation option: the facts to hide, where they
// are, and the score and scenario support left. omitScenarios leaves the
// scenario support out, for an output that does not show scenarios.
func cutOption(o domain.RemediationOption, best bool, name func(string) string, omitScenarios bool) option {
	labels := []string{}
	for _, c := range o.Categories {
		labels = append(labels, category(c))
	}
	x := option{Title: "Hide " + strings.Join(labels, " + "), After: number(o.PESAfter, 1), Cost: number(o.Cost, 1), Best: best, Places: len(o.Actions), VectorAfter: o.VectorAfter}
	// The same value on several pages is one thing to hide.
	index := map[string]int{}
	for _, a := range o.Actions {
		key := a.Category + "|" + factGroupKey(a.Category, clean(a.Value))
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
	if !omitScenarios {
		for id := range o.Support {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		title, _ := scenarioName(id)
		x.SupportAfter = append(x.SupportAfter, fmt.Sprintf("%s %d%%", title, percent(o.Support[id])))
	}
	return x
}

func joinHuman(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
}

func number(v float64, digits int) string {
	s := fmt.Sprintf("%.*f", digits, v)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// points shows a Shapley share with digits decimals: two on the 0-10 PES 1.0
// scale, where one decimal would round most shares away, one on the
// experimental 0-100 scale.
func points(v float64, digits int) string {
	scale := math.Pow(10, float64(digits))
	v = math.Round(v*scale) / scale
	switch {
	case v > 0:
		return fmt.Sprintf("+%.*f", digits, v)
	case v < 0:
		return fmt.Sprintf("−%.*f", digits, -v)
	}
	return fmt.Sprintf("%.*f", digits, 0.0)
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

// sourceKind names what a confirmed URL actually is; see pagekind.Classify.
func sourceKind(raw string) (string, bool) { return pagekind.Classify(raw) }

type account struct {
	Name, URL, Host, Kind, Points string
	Profile                       bool
	score                         float64
}

type fact struct {
	Value, Account, Kind, Points, URL, Host string
	Places                                  int
	score                                   float64
}

type factGroup struct {
	Label string
	Facts []fact
}

type dimension struct {
	Label, Hint, Value, Weight string
	Percent                    int
}

// metric is one PES 1.0 base metric row.
type metric struct {
	Code, Label, Hint, Level, Constant string
	Evidence                           int
}

type scenario struct {
	ID            string
	Name, Hint    string
	Open          bool
	Support       int
	Met, Missing  []string
	KeyFacts      []string
	EvidenceCount int
	Narrative     *Narrative
}

type step struct {
	Value, Label string
	Where        []string
}

type option struct {
	Title, After, Cost string
	VectorAfter        string
	Summary            string
	Best               bool
	Steps              []step
	Places             int
	SupportAfter       []string
}

type view struct {
	ScoreHistory                                      string
	Embedded                                          bool
	ID, Subject, Generated, Policy, Engine, InputHash string
	Demo                                              bool
	Status, PES, PESNote, Coverage, MinimumCoverage   string
	Started, Updated                                  string
	Authorization                                     *Authorization
	Accounts                                          []account
	ProfileCount                                      int
	SourceCount                                       int
	LeftOut                                           string
	FactCount                                         int
	Facts                                             []factGroup
	Dimensions                                        []dimension
	Metrics                                           []metric
	Vector, Severity                                  string
	Scenarios                                         []scenario
	Threshold, OpenCount                              int
	Before                                            string
	Options                                           []option
	Targets                                           []option
	Limitations                                       []string
	NarrativeModel                                    string
	HasNarrative                                      bool
	Brief                                             Briefing
	Held                                              []FactRow
	Posts                                             *PostReading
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
// scenarios and the exposed facts, already labelled. MetCategories holds the
// machine-readable policy categories behind the display labels, so the
// narrator can attach the right facts to each scenario.
type ScenarioSeed struct {
	ID, Name          string
	Met, Missing      []string
	MetCategories     []string
	MissingCategories []string
}

type FactSeed struct {
	Category, Label, Value, Account string
	// Where names the kind of page the value was published on, such as
	// "Instagram post". It tells the narrator what a stranger searching the
	// name would plausibly have read.
	Where string
	// Quote is the exact public text the value was read from, such as the
	// sentence of a caption. It is the difference between a bare tag and a
	// detail a narrator can make concrete, so it travels with the fact.
	Quote string
	// Use says how a scammer could name the value to sound like someone who
	// knows the person. It is already written by the caption reader.
	Use string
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
	// Without a score because too few searches finished, the facts found so
	// far still decide which messages can be written, so they are narrated.
	if !accepted || (r.PES == nil && r.Coverage >= r.MinimumCoverage) {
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
			seed.MetCategories = append(seed.MetCategories, c)
		}
		for _, c := range s.Missing {
			seed.Missing = append(seed.Missing, category(c))
			seed.MissingCategories = append(seed.MissingCategories, c)
		}
		scenarios = append(scenarios, seed)
	}
	if len(scenarios) == 0 {
		return subject, nil, nil
	}
	name := accountNamer(cardMap(in.Case))
	cards := cardMap(in.Case)
	// Texture is the public sentence a value came from and the reader's note on
	// how a scammer would use it. Both are what make a scenario specific, so
	// they are indexed here and attached to the matching fact row. Without them
	// the narrator only sees short tags and writes a template.
	byCategoryValue, byValue := factTextures(in.Case, r)
	{
		// The same value usually appears on several confirmed accounts or in
		// several snippets. Give the narrator one row per value so repeated
		// interests do not crowd out the rest of the evidence.
		index := map[string]int{}
		for _, f := range exposedFacts(in.Case, r) {
			// Hashtags copied from a caption are tags, not details a scammer
			// would speak of, so they never reach the narrator.
			value := withoutHashtags(clean(f.Value))
			if value == "" {
				continue
			}
			kind, _ := sourceKind(cards[f.CandidateID].URL)
			key := f.Category + "|" + strings.ToLower(value)
			if i, ok := index[key]; ok {
				account := name(f.CandidateID)
				if account != "" && !strings.Contains(facts[i].Account, account) {
					facts[i].Account += ", " + account
				}
				if kind != "" && !strings.Contains(facts[i].Where, kind) {
					if facts[i].Where == "" {
						facts[i].Where = kind
					} else {
						facts[i].Where += ", " + kind
					}
				}
				continue
			}
			index[key] = len(facts)
			seed := FactSeed{Category: f.Category, Label: category(f.Category), Value: value, Account: name(f.CandidateID), Where: kind}
			// Prefer the caption's own sentence and use note; fall back to the
			// derived clue's quote keyed by category so a school and a place
			// never borrow each other's sentences.
			t := byValue[lowerFold(value)]
			if d, ok := byCategoryValue[textureKey(f.Category, value)]; ok && t.quote == "" {
				t.quote = d.quote
			}
			seed.Quote = clipRunes(clean(t.quote), 240)
			seed.Use = clipRunes(clean(t.use), 200)
			facts = append(facts, seed)
		}
	}
	return subject, scenarios, facts
}

// factTexture is the public sentence a value was read from and the reader's
// note on how a scammer would name it.
type factTexture struct{ quote, use string }

// textureKey pairs a category with its value so a school and a place that
// happen to share a word never borrow each other's sentence.
func textureKey(category, value string) string {
	return strings.ToLower(category) + "|" + lowerFold(value)
}

// factTextures indexes the quotes and use notes a report already holds. Derived
// clues carry a quote keyed by category; caption facts carry both a quote and a
// use note keyed by value. Both the narrator and the deterministic briefing
// read from this one index so they describe the same public text.
func factTextures(c domain.Case, r domain.Report) (byCategoryValue, byValue map[string]factTexture) {
	byCategoryValue = map[string]factTexture{}
	byValue = map[string]factTexture{}
	for _, f := range r.DerivedFacts {
		if strings.TrimSpace(f.Quote) == "" {
			continue
		}
		k := textureKey(f.Category, f.Value)
		if _, ok := byCategoryValue[k]; !ok {
			byCategoryValue[k] = factTexture{quote: f.Quote}
		}
	}
	for _, f := range c.CaptionFacts {
		v := lowerFold(f.Value)
		if v == "" {
			continue
		}
		t := byValue[v]
		if t.quote == "" {
			t.quote = f.Quote
		}
		if t.use == "" {
			t.use = f.Use
		}
		byValue[v] = t
	}
	return byCategoryValue, byValue
}

// textureFor finds the best texture for one fact: the caption's own quote and
// use first, then the derived clue's quote keyed by category.
func textureFor(category, value string, byCategoryValue, byValue map[string]factTexture) factTexture {
	t := byValue[lowerFold(value)]
	if d, ok := byCategoryValue[textureKey(category, value)]; ok {
		if t.quote == "" {
			t.quote = d.quote
		}
		if t.use == "" {
			t.use = d.use
		}
	}
	return t
}

// lowerFold lowercases and collapses whitespace for a lookup key. It is not as
// thorough as the narrator's accent folding, but a value and its quote come
// from the same source, so case and spacing are the only differences that
// matter here.
func lowerFold(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// clipRunes keeps at most n runes of s, so one long quote cannot crowd the
// model's input budget.
func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n]))
}

// withoutHashtags drops the #tags from a value and keeps the words around
// them; a value made only of tags becomes empty.
func withoutHashtags(value string) string {
	words := strings.Fields(value)
	kept := words[:0]
	for _, w := range words {
		if !strings.HasPrefix(w, "#") {
			kept = append(kept, w)
		}
	}
	return strings.Join(kept, " ")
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
	digits := 1
	if r.Vector != "" {
		digits = 2
	}
	v := view{
		ScoreHistory:    in.ScoreHistory,
		ID:              in.ID,
		Subject:         clean(in.Case.Target.Name),
		Embedded:        in.Embedded,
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
			kind, profile := sourceKind(cards[id].URL)
			a := account{Name: name(id), URL: cards[id].URL, Host: host(cards[id].URL), Kind: kind, Profile: profile}
			if profile {
				v.ProfileCount++
			} else {
				v.SourceCount++
			}
			if p, ok := accountPoints[id]; ok {
				a.Points, a.score = points(p, digits), p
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
		if r.Vector != "" {
			v.PES = fmt.Sprintf("%.1f", *r.PES)
			v.Vector, v.Severity = r.Vector, r.Severity
			v.PESNote = "Draft index from 0.0 to 10.0 (PES 1.0 draft): its constants imitate CVSS and are not yet calibrated. It measures the material available to a scammer, not the probability that the person will be phished."
			if r.Coverage < r.MinimumCoverage {
				v.PESNote += fmt.Sprintf(" Only %s of the sources completed (the policy expects %s), so this is a lower bound.", v.Coverage, v.MinimumCoverage)
			}
		}
	} else {
		switch {
		case accepted == 0:
			v.PESNote = "No confirmed profile belongs to the subject, so nothing is scored."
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
		type location struct {
			group *factGroup
			at    int
		}
		index := map[string]location{}
		for _, f := range a.Facts {
			value := clean(f.Value)
			if value == "" {
				continue
			}
			label := category(f.Category)
			if groups[label] == nil {
				groups[label] = &factGroup{Label: label}
				labels = append(labels, label)
			}
			// One row per value. The same interest on nine accounts is one
			// thing to understand, not nine near-identical lines; the same
			// school written several ways is also one row.
			key := f.Category + "|" + factGroupKey(f.Category, value)
			if hit, ok := index[key]; ok {
				item := &hit.group.Facts[hit.at]
				item.score += f.Shapley
				if f.Source == "observed" {
					item.Kind = "observed"
				}
				account := name(f.CandidateID)
				if account != "" && !strings.Contains(item.Account, account) {
					item.Account = account
				}
				item.Places++
				item.Points = points(item.score, digits)
				continue
			}
			kind := "observed"
			if f.Source == "derived" {
				kind = "read from profile text"
			}
			item := fact{Value: value, Account: name(f.CandidateID), Kind: kind, score: f.Shapley, Places: 1}
			item.Points = points(item.score, digits)
			item.URL = sourceURL(f.EvidenceIDs, evidence)
			if item.URL == "" {
				// Search snippets cite the local search engine; the page
				// they describe is the account itself.
				item.URL, item.Kind = cards[f.CandidateID].URL, item.Kind+" in a search result"
			}
			item.Host = host(item.URL)
			groups[label].Facts = append(groups[label].Facts, item)
			index[key] = location{group: groups[label], at: len(groups[label].Facts) - 1}
			v.FactCount++
		}
		for _, l := range labels {
			v.Facts = append(v.Facts, *groups[l])
		}
	}

	for _, code := range scoring.Metrics10 {
		m, ok := r.Metrics[code]
		if !ok {
			continue
		}
		x := metricNames[code]
		v.Metrics = append(v.Metrics, metric{Code: code + ":" + m.Code, Label: x[0], Hint: x[1], Level: m.Level, Constant: number(m.Constant, 2), Evidence: len(m.EvidenceIDs) + len(m.CandidateIDs)})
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
	if accepted > 0 && !in.OmitScenarios {
		for _, s := range r.Scenarios {
			title, hint := scenarioName(s.ID)
			x := scenario{ID: s.ID, Name: title, Hint: hint, Open: s.Support >= threshold, Support: percent(s.Support), EvidenceCount: len(s.EvidenceIDs), KeyFacts: keyFacts(s, r.Attributions)}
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
		for _, t := range m.Targets {
			x := cutOption(t.Option, false, name, in.OmitScenarios)
			x.Title = fmt.Sprintf("Below %s (%s or lower): %s", number(t.Below, 1), t.Severity, x.Title)
			v.Targets = append(v.Targets, x)
		}
		for i, o := range m.Options {
			v.Options = append(v.Options, cutOption(o, i == 0, name, in.OmitScenarios))
		}
	}
	v.Brief = Brief(in.Case, r, scenarioThreshold(in))
	if in.OmitScenarios {
		v.Brief.Messages = nil
		if v.Brief.ScoreOutcome != "" {
			v.Brief.Outcome = v.Brief.ScoreOutcome
		}
	}
	v.Posts = Posts(in.Case)
	for _, f := range ReviewFacts(in.Case, r) {
		if f.Status != "counted" && f.Status != "mine" {
			v.Held = append(v.Held, f)
		}
	}
	for i, m := range v.Brief.Messages {
		if n, ok := in.Narratives[m.ID]; ok && m.Possible {
			copy := n
			v.Brief.Messages[i].Narrative = &copy
		}
	}
	return v
}
