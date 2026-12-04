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
	Summary string
	// PersonalizedExample is one coherent, third-person attack story built
	// from the subject's real facts. It is an illustration for awareness, not
	// a message that can be sent.
	PersonalizedExample string
	// WhyBelievable explains which exact facts make the story coherent.
	WhyBelievable    string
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
		key := f.Category + "|" + strings.ToLower(value)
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

var instagramReserved = map[string]bool{
	"about": true, "accounts": true, "developer": true, "directory": true,
	"explore": true, "legal": true, "p": true, "reel": true, "reels": true,
	"stories": true, "tv": true,
}

// sourceKind names what a confirmed URL actually is. A profile represents the
// person; a post, video or document is a public source where the person or
// their details appeared. The distinction matters because a group post is not
// a second account and does not prove that the subject posted it.
func sourceKind(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "Web page", false
	}
	hostname := strings.ToLower(host(raw))
	segments := []string{}
	for _, part := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if part != "" {
			segments = append(segments, part)
		}
	}
	first := ""
	if len(segments) > 0 {
		first = strings.ToLower(segments[0])
	}
	contains := func(want string) bool {
		for _, part := range segments {
			if strings.EqualFold(part, want) {
				return true
			}
		}
		return false
	}
	switch {
	case hostname == "instagram.com" || strings.HasSuffix(hostname, ".instagram.com"):
		if len(segments) == 1 && !instagramReserved[first] {
			return "Instagram profile", true
		}
		return "Instagram post", false
	case hostname == "facebook.com" || strings.HasSuffix(hostname, ".facebook.com"):
		switch {
		case first == "groups" && (contains("posts") || contains("permalink")):
			return "Facebook group post", false
		case first == "groups":
			return "Facebook group", false
		case first == "photo.php" || contains("photos"):
			return "Facebook photo", false
		case first == "watch" || first == "reel" || first == "videos":
			return "Facebook video", false
		case first == "events":
			return "Facebook event", false
		case first == "marketplace":
			return "Facebook marketplace post", false
		case first == "story.php" || first == "permalink.php":
			return "Facebook post", false
		case first == "profile.php" || first == "people" || len(segments) == 1:
			return "Facebook profile", true
		default:
			return "Facebook page or post", false
		}
	case hostname == "linkedin.com" || strings.HasSuffix(hostname, ".linkedin.com"):
		switch {
		case first == "in":
			return "LinkedIn profile", true
		case first == "company" || first == "school":
			return "LinkedIn page", false
		case first == "posts" || first == "pulse":
			return "LinkedIn post", false
		default:
			return "LinkedIn page", false
		}
	case hostname == "youtu.be":
		return "YouTube video", false
	case hostname == "youtube.com" || strings.HasSuffix(hostname, ".youtube.com"):
		switch first {
		case "watch", "shorts", "embed", "live":
			return "YouTube video", false
		case "channel", "c", "user":
			return "YouTube channel", true
		default:
			if strings.HasPrefix(first, "@") {
				return "YouTube channel", true
			}
			return "YouTube page", false
		}
	case hostname == "anyflip.com" || strings.HasSuffix(hostname, ".anyflip.com"),
		hostname == "slideshare.net" || strings.HasSuffix(hostname, ".slideshare.net"),
		hostname == "scribd.com" || strings.HasSuffix(hostname, ".scribd.com"):
		return "Document", false
	case hostname == "docs.google.com" && first == "document":
		return "Document", false
	case hostname == "tiktok.com" || strings.HasSuffix(hostname, ".tiktok.com"):
		if contains("video") {
			return "TikTok video", false
		}
		if strings.HasPrefix(first, "@") {
			return "TikTok profile", true
		}
		return "TikTok page", false
	case hostname == "x.com" || hostname == "twitter.com" || strings.HasSuffix(hostname, ".twitter.com"):
		if contains("status") {
			return "X post", false
		}
		return "X profile", len(segments) == 1
	case hostname == "github.com" || strings.HasSuffix(hostname, ".github.com"):
		if len(segments) == 1 {
			return "GitHub profile", true
		}
		return "GitHub page", false
	default:
		return "Web page", false
	}
}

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

// PlainSummary is the short, non-technical explanation shown before the
// detailed score sections. It uses everyday words and never requires the
// reader to know what Shapley values or scenario prerequisites are.
type PlainSummary struct {
	Lead   string   `json:"lead"`
	Points []string `json:"points,omitempty"`
	Action string   `json:"action,omitempty"`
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
	ProfileCount                                      int
	SourceCount                                       int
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
	Plain                                             PlainSummary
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
	if a := r.Attributions; a != nil {
		// The same value usually appears on several confirmed accounts or in
		// several snippets. Give the narrator one row per value so repeated
		// interests do not crowd out the rest of the evidence.
		index := map[string]int{}
		for _, f := range a.Facts {
			value := clean(f.Value)
			if value == "" {
				continue
			}
			key := f.Category + "|" + strings.ToLower(value)
			if i, ok := index[key]; ok {
				account := name(f.CandidateID)
				if account != "" && !strings.Contains(facts[i].Account, account) {
					facts[i].Account += ", " + account
				}
				continue
			}
			index[key] = len(facts)
			facts = append(facts, FactSeed{Category: f.Category, Label: category(f.Category), Value: value, Account: name(f.CandidateID)})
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
			kind, profile := sourceKind(cards[id].URL)
			a := account{Name: name(id), URL: cards[id].URL, Host: host(cards[id].URL), Kind: kind, Profile: profile}
			if profile {
				v.ProfileCount++
			} else {
				v.SourceCount++
			}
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
			// thing to understand, not nine near-identical lines.
			key := label + "|" + strings.ToLower(value)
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
				item.Points = points(item.score)
				continue
			}
			kind := "observed"
			if f.Source == "derived" {
				kind = "read from profile text"
			}
			item := fact{Value: value, Account: name(f.CandidateID), Kind: kind, score: f.Shapley, Places: 1}
			item.Points = points(item.score)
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
	v.Plain = Plain(r, scenarioThreshold(in), v.PESNote)
	return v
}

// Plain builds the non-technical summary shared by the HTML report and the
// web UI. The threshold is optional: when it is zero, the report's own
// remediation threshold is used. The note explains an empty score and may be
// omitted by callers that already show their own explanation.
func Plain(r domain.Report, threshold float64, note string) PlainSummary {
	p := PlainSummary{}
	if threshold <= 0 {
		threshold = 0.5
		if r.Remediation != nil && r.Remediation.Threshold > 0 {
			threshold = r.Remediation.Threshold
		}
	}
	if r.PES == nil {
		p.Lead = "There is not enough confirmed public evidence to calculate an exposure score yet."
		if note != "" {
			p.Points = append(p.Points, note)
		}
		p.Action = "Confirm the accounts that really belong to you, then save the review. If source coverage is low, run the search again later."
		return p
	}

	open := 0
	for _, s := range r.Scenarios {
		if s.Support >= threshold {
			open++
		}
	}
	facts := factValueCount(r.Attributions)
	factWord := "facts"
	if facts == 1 {
		factWord = "fact"
	}
	themeWord := "themes"
	if len(r.Scenarios) == 1 {
		themeWord = "theme"
	}
	p.Lead = fmt.Sprintf("Your confirmed profiles and public sources expose %d distinct %s. You have enough public facts for %d of %d common phishing %s.", facts, factWord, open, len(r.Scenarios), themeWord)

	interests := uniqueValues(r.Attributions, "hobby")
	if len(interests) > 4 {
		interests = interests[:4]
	}
	if len(interests) > 0 {
		p.Points = append(p.Points, "Interests an attacker can use as a hook: "+joinHuman(interests)+".")
	}
	contacts := countValues(r.Attributions, "email", "phone", "messaging_account", "username")
	if len(contacts) > 0 {
		p.Points = append(p.Points, "Public ways to reach you: "+joinHuman(contacts)+".")
	}
	if top, ok := strongestScenario(r.Scenarios); ok {
		name, _ := scenarioName(top.ID)
		p.Points = append(p.Points, fmt.Sprintf("The strongest theme is %s, with %d%% of its required facts public.", name, percent(top.Support)))
	}
	p.Points = append(p.Points, "This score is an experimental comparison of public information, not a probability that you will be phished.")

	if m := r.Remediation; m != nil && len(m.Options) > 0 {
		top := m.Options[0]
		seen := map[string]bool{}
		values := []string{}
		for _, a := range top.Actions {
			value := clean(a.Value)
			key := a.Category + "|" + strings.ToLower(value)
			if value == "" || seen[key] {
				continue
			}
			seen[key] = true
			values = append(values, value)
		}
		more := ""
		if len(values) > 3 {
			more = fmt.Sprintf(" (and %d more facts)", len(values)-3)
			values = values[:3]
		}
		p.Action = fmt.Sprintf("The lowest-cost change is to hide %s%s. The model estimates this lowers the exposure score from %s to %s and leaves every open theme below its threshold.", joinHuman(values), more, number(m.PESBefore, 1), number(top.PESAfter, 1))
	} else if open > 0 {
		p.Action = "No combination of facts under this policy leaves every open theme below its threshold. Start with the facts you can remove or make private, then re-run the assessment."
	} else {
		p.Action = "No phishing theme is open under this policy, so no fact needs hiding right now. Re-run the assessment if your public profile changes."
	}
	return p
}

// factValueCount counts facts the way the report table does: one row per
// category and value, however many accounts repeat it.
func factValueCount(a *domain.Attributions) int {
	if a == nil {
		return 0
	}
	seen := map[string]bool{}
	n := 0
	for _, f := range a.Facts {
		value := clean(f.Value)
		if value == "" {
			continue
		}
		key := f.Category + "|" + strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		n++
	}
	return n
}

func strongestScenario(list []domain.Scenario) (domain.Scenario, bool) {
	if len(list) == 0 {
		return domain.Scenario{}, false
	}
	top := list[0]
	for _, s := range list[1:] {
		if s.Support > top.Support {
			top = s
		}
	}
	return top, true
}

func uniqueValues(a *domain.Attributions, categories ...string) []string {
	if a == nil {
		return nil
	}
	want := map[string]bool{}
	for _, c := range categories {
		want[c] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, f := range a.Facts {
		value := clean(f.Value)
		key := strings.ToLower(value)
		if !want[f.Category] || value == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	return out
}

func countValues(a *domain.Attributions, categories ...string) []string {
	if a == nil {
		return nil
	}
	out := []string{}
	labels := map[string]string{"email": "email", "phone": "phone number", "messaging_account": "messaging account", "username": "username"}
	for _, c := range categories {
		if n := len(uniqueValues(a, c)); n > 0 {
			word := labels[c]
			if word == "" {
				word = strings.ReplaceAll(c, "_", " ")
			}
			out = append(out, plural(n, word))
		}
	}
	return out
}
