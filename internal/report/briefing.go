package report

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
)

// Briefing is the plain-language reading of a report for the person whose
// exposure was checked. It answers three questions in everyday words: how
// exposed am I, what gives me away, and what should I do first. The web UI
// and the HTML report both render it, so the wording lives in one place.
// Scores, Shapley values, thresholds and costs stay in the technical
// sections; nothing here requires knowing what they are.
type Briefing struct {
	// Scored is false when no score could be calculated; Headline and Next
	// then say why and what to do.
	Scored bool `json:"scored"`
	// Level is the score's category: None, Low, Medium, High or Critical
	// for PES 1.0 (Low, Moderate, High or Very high for the experimental
	// formula). LevelKey is its CSS-safe form. Both are empty when Scored is
	// false.
	Level    string `json:"level,omitempty"`
	LevelKey string `json:"level_key,omitempty"`
	// Score is the score as shown: one decimal out of 10 for PES 1.0, a
	// whole number out of 100 for the experimental formula. ScoreText says
	// it with its scale, such as "6.9 out of 10", and Vector is the PES 1.0
	// vector the score comes from.
	Score     float64 `json:"score"`
	ScoreText string  `json:"score_text,omitempty"`
	Vector    string  `json:"vector,omitempty"`
	Headline  string  `json:"headline"`
	Context   string  `json:"context"`
	Caveat    string  `json:"caveat"`
	Next      string  `json:"next,omitempty"`
	// Findings are the kinds of information that raise exposure most.
	Findings []Finding `json:"findings,omitempty"`
	// Messages are the kinds of scam message the public facts support.
	Messages []Message `json:"messages,omitempty"`
	// Confirm asks the subject about contacts that may be someone else's;
	// they are left out of everything above until answered.
	Confirm string `json:"confirm,omitempty"`
	// Public explains, to someone whose details are widely published, why
	// those details are left out and where their risk is instead.
	Public string `json:"public,omitempty"`
	Steps  []Step `json:"steps,omitempty"`
	// Outcome says what the steps change, in words.
	Outcome      string `json:"outcome,omitempty"`
	ScoreOutcome string `json:"score_outcome,omitempty"`
	// Stages are smaller first steps under PES 1.0: what to hide to bring
	// the score down one level at a time, when hiding everything the steps
	// above list is a lot to ask.
	Stages []Stage `json:"stages,omitempty"`
}

// Stage is the least to hide to bring the score down to Level or lower.
type Stage struct {
	Level string `json:"level"`
	Text  string `json:"text"`
	// Score is the change, such as "9.8 → 6.5"; Details counts the values
	// to hide.
	Score   string `json:"score"`
	Details int    `json:"details"`
}

// Finding is one kind of exposed information, such as a phone number or the
// events a person took part in.
type Finding struct {
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Values string `json:"values"`
	Why    string `json:"why"`
	Where  string `json:"where"`
	// Impact is Major, Moderate or Minor: how much of the score this kind of
	// information accounts for.
	Impact    string `json:"impact"`
	ImpactKey string `json:"impact_key"`
}

// Message is one kind of scam message and whether the public facts are
// enough to write a convincing one.
type Message struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Possible    bool   `json:"possible"`
	Status      string `json:"status"`
	Why         string `json:"why"`
	// Narrative is the optional local-model story for a possible message.
	// It is attached after the person asks for scenarios.
	Narrative *Narrative `json:"narrative,omitempty"`
}

// Step is one concrete action, with the pages where it applies.
type Step struct {
	Additional bool    `json:"additional,omitempty"`
	Text       string  `json:"text"`
	Reason     string  `json:"reason,omitempty"`
	Places     []Place `json:"places,omitempty"`
}

// Place is a page where a step applies.
type Place struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	URL  string `json:"url,omitempty"`
}

// bucket groups fact categories into one kind of information a person
// recognizes, and says why that kind matters to a scammer.
type bucket struct {
	key, title, why string
	// plural is the title when several values are shown; empty keeps title.
	plural  string
	same    func(string) string
	contact bool
}

var buckets = []bucket{
	{key: "phone", title: "Your phone number", plural: "Your phone numbers", why: "Anyone can call, text, or WhatsApp you directly, so a scam message can reach you.", same: phoneKey, contact: true},
	{key: "email", title: "Your email address", plural: "Your email addresses", why: "Anyone can email you directly, including fake login, invoice, or prize messages.", same: strings.ToLower, contact: true},
	{key: "messaging", title: "Your messaging account", why: "Anyone can message you directly on this app.", contact: true},
	{key: "username", title: "Your username", why: "It leads straight to your account, where a scammer can learn more about you and message you."},
	{key: "name", title: "Your name", why: "Your name ties these pages together, so anyone who searches for you finds them."},
	{key: "study", title: "Where you study", why: "A scammer can pretend to be your school, a lecturer, or classmates."},
	{key: "work", title: "Your work", why: "A scammer can pretend to be your employer, a colleague, or a client."},
	{key: "colleagues", title: "People you work with", why: "A scammer can pretend to be someone you already know."},
	{key: "contacts", title: "People close to you", why: "A scammer can pretend to be a friend or family member and ask for money, a code, or a favour."},
	{key: "interests", title: "Your interests and communities", why: "People trust messages about things they care about, so a scammer can pose as a fellow fan or group member."},
	{key: "groups", title: "Groups and teams you belong to", why: "A scammer can pretend to be a teammate or the group's organizer."},
	{key: "events", title: "Events you took part in", why: "A scammer can pretend to be the organizers and send a believable event update or prize notice."},
	{key: "location", title: "Where you are", why: "Mentioning your area makes a fake message sound local and familiar."},
	{key: "identifier", title: "An ID number", why: "An ID number can make a fake official message look genuine."},
	{key: "birth", title: "Your birth details", why: "Birth details are often used to answer security questions."},
	{key: "other", title: "Other details about you", why: "Each detail helps a scammer make a message sound personal."},
}

var bucketOf = map[string]string{
	"phone": "phone", "email": "email", "page_email": "email", "messaging_account": "messaging",
	"username": "username", "name": "name", "profile_display_name": "name", "alias": "name",
	"education": "study", "employment": "work", "workplace": "work", "occupation": "work",
	"role": "work", "public_office": "work", "organization_label": "work",
	"professional_relationship": "colleagues", "personal_relationship": "contacts", "hobby": "interests", "community": "interests",
	"membership": "groups", "event_label": "events", "public_event": "events",
	"location": "location", "location_label": "location", "identifier": "identifier",
	"birth_info": "birth",
}

// missingNoun names, for a closed scam type, what the scammer does not know.
var missingNoun = map[string]string{
	"email": "your email address", "phone": "your phone number", "messaging_account": "a way to message you",
	"channel":   "a way to reach you",
	"workplace": "where you work", "employment": "where you work", "role": "your job title",
	"professional_relationship": "who you work with", "personal_relationship": "the people close to you", "education": "where you study",
	"hobby": "your interests", "community": "your communities", "public_event": "events you attend",
	"event_label": "events you attend", "location": "where you are", "username": "your username",
	"identifier": "an ID number",
}

var messageNames = map[string][2]string{
	"campus_request":         {"A message pretending to be your campus", "It seems to come from your university, a lecturer, or classmates."},
	"community_event":        {"An invite from a group or event you care about", "It seems to come from a hobby community or an event's organizers."},
	"work_related_request":   {"A message pretending to be your workplace", "It seems to come from your employer, a colleague, or a client."},
	"personal_trust_request": {"A message from someone close to you", "It seems to come from a close friend or family member and asks for help, money, or a code."},
	"marketplace_request":    {"A marketplace deal gone wrong", "It seems to come from a buyer or seller about a listing, a transfer, or a parcel pickup."},
	"courier_parcel":         {"A courier holding your parcel", "It mentions your address and a delivery fee or a tracking problem."},
	"job_recruiter":          {"A recruiter with a job vacancy", "It names your workplace and role and offers an interview or a position."},
	"account_security":       {"A warning about your account", "It quotes a code or ID you recognize and asks you to verify or share it."},
	"it_helpdesk":            {"A message from the IT helpdesk", "It names your workplace and asks for your password or to install software."},
	"reunion_alumni":         {"A message from the alumni office", "It names your school or university and a reunion, a directory, or a donation drive."},
}

// messageAngle finishes a sentence about the public details a type of scam
// message would lean on. It replaces the flat "A scammer could mention X, Y,
// Z." list with a line that says how the message would actually read, so the
// rules-only report is specific even without a local model.
var messageAngle = map[string]string{
	"campus_request":         "A message that named %s would read as ordinary business from the campus.",
	"community_event":        "A message that named %s would sound like a fellow member or an organizer from that community.",
	"work_related_request":   "A message that named %s would sound like a colleague, client, or employer already in the picture.",
	"personal_trust_request": "A message that named %s could pass as a friend or relative asking for help.",
	"marketplace_request":    "A message that named %s would fit a routine buyer or seller conversation.",
	"courier_parcel":         "A message that named %s would sound like a routine delivery notice.",
	"job_recruiter":          "A message that named %s would sound like a recruiter who already knows the field.",
	"account_security":       "A message that named %s would sound like a routine security check from a service in use.",
	"it_helpdesk":            "A message that named %s would sound like the helpdesk at work.",
	"reunion_alumni":         "A message that named %s would sound like the alumni office or an old classmate.",
}

// messageWhy composes the deterministic reason line for one open message.
func messageWhy(id string, hooks []string) string {
	phrase := joinHuman(hooks)
	if format, ok := messageAngle[id]; ok {
		return fmt.Sprintf(format, phrase)
	}
	return "A message that named " + phrase + " would sound like it comes from someone who already knows the person."
}

// quoteFragment trims a public sentence to a short, safe fragment for the
// rules-only briefing. Hashtags, links and very short or very long text are
// skipped: they add noise rather than a recognisable detail.
func quoteFragment(s string) string {
	s = clean(withoutHashtags(strings.ReplaceAll(s, "\n", " ")))
	if s == "" || strings.Contains(strings.ToLower(s), "http") {
		return ""
	}
	if len([]rune(s)) < 12 {
		return ""
	}
	return strings.TrimSpace(clipRunes(s, 140))
}

func bucketByKey(key string) bucket {
	for _, b := range buckets {
		if b.key == key {
			return b
		}
	}
	return buckets[len(buckets)-1]
}

func bucketFor(category string) bucket {
	if key, ok := bucketOf[category]; ok {
		return bucketByKey(key)
	}
	return bucketByKey("other")
}

// namedPeopleFirst lists a name before an @handle, keeping the order within
// each kind. A handle reads as an account, a name reads as a person.
func namedPeopleFirst(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if !strings.HasPrefix(strings.TrimSpace(v), "@") {
			out = append(out, v)
		}
	}
	for _, v := range values {
		if strings.HasPrefix(strings.TrimSpace(v), "@") {
			out = append(out, v)
		}
	}
	if len(out) != len(values) {
		return values
	}
	return out
}

// level turns a score into a word: the PES 1.0 severity for a report with a
// vector, otherwise the experimental 0-100 bands. Both are reading aids, as
// uncalibrated as the scores themselves.
func level(r domain.Report, score float64) (string, string) {
	if r.Vector != "" {
		word := scoring.Severity10(score)
		return word, strings.ToLower(word)
	}
	switch {
	case score >= 75:
		return "Very high", "very-high"
	case score >= 50:
		return "High", "high"
	case score >= 25:
		return "Moderate", "moderate"
	}
	return "Low", "low"
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

// phoneKey reduces a number to its digits, with a +62 country code written
// as a leading 0, so one number written two ways is listed once.
func phoneKey(s string) string {
	d := digits(s)
	if strings.HasPrefix(d, "62") {
		d = "0" + d[2:]
	}
	return d
}

// dedupe is what two values of a bucket must share to be listed once. Values
// are shown in full: the person needs them to tell whether a page is theirs.
func (b bucket) dedupe(value string) string {
	if b.same != nil {
		if k := b.same(value); k != "" {
			return k
		}
	}
	return strings.ToLower(value)
}

// pluralKind writes "an Instagram profile" or "2 Facebook group posts".
func pluralKind(kind string, n int) string {
	lower := kind
	if strings.HasPrefix(kind, "Web page") || strings.HasPrefix(kind, "Document") || strings.HasPrefix(kind, "News") || strings.HasPrefix(kind, "Encyclopedia") {
		lower = strings.ToLower(kind[:1]) + kind[1:]
	}
	if n == 1 {
		article := "a "
		if strings.ContainsRune("AEIOUaeiou", rune(lower[0])) {
			article = "an "
		}
		return article + lower
	}
	return fmt.Sprintf("%d %ss", n, lower)
}

// whereFound describes the pages behind a set of accounts in words, such as
// "your Instagram profile and 2 Facebook group posts". Profiles were
// confirmed as the person's own; posts and documents only mention them.
func whereFound(ids []string, cards map[string]identity.ReviewCard) string {
	counts := map[string]int{}
	profile := map[string]bool{}
	order := []string{}
	for _, id := range ids {
		kind, own := sourceKind(cards[id].URL)
		if counts[kind] == 0 {
			order = append(order, kind)
		}
		counts[kind]++
		profile[kind] = own
	}
	parts := []string{}
	for _, kind := range order {
		switch {
		case profile[kind] && counts[kind] == 1:
			parts = append(parts, "your "+kind)
		case profile[kind]:
			parts = append(parts, fmt.Sprintf("%d of your %ss", counts[kind], kind))
		default:
			parts = append(parts, pluralKind(kind, counts[kind]))
		}
	}
	return joinHuman(parts)
}

// joinOr lists items for a negative sentence: "a, b, or c".
func joinOr(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " or " + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", or " + items[len(items)-1]
}

type findingTotals struct {
	bucket bucket
	score  float64
	values []string
	seen   map[string]bool
	ids    []string
	idSeen map[string]bool
	// pageValues and pageIDs leave out email addresses that only public Git
	// commits show (see add).
	pageValues []string
	pageSeen   map[string]bool
	pageIDs    []string
	pageIDSeen map[string]bool
}

// Brief builds the plain-language briefing for a scored or unscored report.
// The threshold is the scenario threshold; zero means the report's own.
func Brief(c domain.Case, r domain.Report, threshold float64) Briefing {
	if threshold <= 0 {
		threshold = 0.5
		if r.Remediation != nil && r.Remediation.Threshold > 0 {
			threshold = r.Remediation.Threshold
		}
	}
	cards := cardMap(c)
	found, profiles, sources := 0, 0, 0
	for _, card := range identity.Cards(c) {
		found++
		if r.IdentityStates[card.CandidateID] != "ACCEPTED" {
			continue
		}
		if _, profile := sourceKind(card.URL); profile {
			profiles++
		} else {
			sources++
		}
	}
	b := Briefing{
		Caveat: "This is an experimental estimate of how much a scammer could learn about you from public pages. It is not the chance that you will be scammed.",
	}
	confirmed := profiles + sources
	b.Context = fmt.Sprintf("We found %s that may be about you.", plural(found, "public page"))
	if confirmed > 0 {
		parts := []string{}
		if profiles > 0 {
			parts = append(parts, plural(profiles, "profile"))
		}
		if sources > 0 {
			word := "post, photo, or document"
			if sources > 1 {
				word = "posts, photos, or documents"
			}
			parts = append(parts, fmt.Sprintf("%d %s that mention you", sources, word))
		}
		b.Context += fmt.Sprintf(" You confirmed %d as yours: %s.", confirmed, joinHuman(parts))
	}

	waiting := map[string]bool{}
	for _, h := range r.HeldFacts {
		if h.Reason == "needs_confirmation" {
			waiting[domain.FactKey(h.Category, h.Value)] = true
		}
	}
	switch n := len(waiting); {
	case n == 1:
		b.Confirm = "We found a phone number or email next to your name on a page that isn't your profile. It may be someone else's, so it isn't counted until you say it's yours."
	case n > 1:
		b.Confirm = fmt.Sprintf("We found %d phone numbers or emails next to your name on pages that aren't your profile. They may be someone else's, so they aren't counted until you say which are yours.", n)
	}

	widely := map[string]string{}
	for _, h := range r.HeldFacts {
		if h.Reason == "common_knowledge" {
			widely[domain.FactKey(h.Category, h.Value)] = h.Value
		}
	}
	if len(r.PublishedOn) > 0 || len(widely) >= publicFigureDetails {
		b.Public = publicNote(r.PublishedOn, widely)
	}

	if r.PES == nil {
		b.Headline = "We can't estimate your exposure yet."
		switch {
		case confirmed == 0:
			b.Next = "Go through the pages we found and mark the ones that are really yours, then save your review."
		case r.Coverage < r.MinimumCoverage:
			b.Next = fmt.Sprintf("Only %d%% of the searches finished, which is too few to judge. Run the search again later.", percent(r.Coverage))
			facts := exposedFacts(c, r)
			var open []string
			b.Messages, open = messages(c, r, facts, threshold)
			if len(open) > 0 {
				b.Next += " This assessment is based only on the pages read so far."
			}
			// Surface what was already found even though no score can be
			// claimed: the details are real, only their effect is unknown.
			b.Findings, b.Steps, b.Outcome = unscoredFindings(facts, cards, findEmailPlaces(c))
		case len(widely) > 0:
			b.Next = "Everything we found about you on the pages you confirmed is already widely published, so none of it gives a scammer an edge. Confirm more of your pages if you have them, especially personal ones."
		default:
			b.Next = "The pages you confirmed don't show any personal details we can assess. Confirm more of your pages if you have them."
		}
		return b
	}

	b.Scored = true
	b.Score, b.ScoreText = shownScore(r, *r.PES)
	b.Vector = r.Vector
	b.Level, b.LevelKey = level(r, *r.PES)

	emails := findEmailPlaces(c)
	totals := map[string]*findingTotals{}
	order := []string{}
	if a := r.Attributions; a != nil {
		for _, f := range a.Facts {
			// An account's share (being reachable and linkable) is not a
			// detail to hide; the findings list details.
			if f.Source == "account" {
				continue
			}
			value := clean(f.Value)
			if value == "" {
				continue
			}
			bk := bucketFor(f.Category)
			t := totals[bk.key]
			if t == nil {
				t = &findingTotals{bucket: bk}
				totals[bk.key] = t
				order = append(order, bk.key)
			}
			t.score += f.Shapley
			t.add(f.Category, f.CandidateID, value, emails)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return totals[order[i]].score > totals[order[j]].score })
	contact := ""
	for _, key := range order {
		t := totals[key]
		if t.bucket.contact && contact == "" {
			contact = key
		}
		if t.score <= 0 || len(b.Findings) == 4 {
			continue
		}
		values := t.values
		if key == "contacts" {
			// "Asher" reads as a person; "@someone" reads as an account, so a
			// name is listed before handles when only a few fit.
			values = namedPeopleFirst(values)
		}
		more := ""
		if len(values) > 3 {
			more = fmt.Sprintf(" and %d more", len(values)-3)
			values = values[:3]
		}
		title := t.bucket.title
		if len(t.values) > 1 && t.bucket.plural != "" {
			title = t.bucket.plural
		}
		why := t.bucket.why
		if key == "username" && len(t.ids) > 1 {
			why = "You use it on more than one site, so your accounts are easy to connect into one picture of you."
		}
		impact, impactKey := "Minor", "minor"
		if share := t.score / math.Max(*r.PES, 1e-9); share >= 0.2 {
			impact, impactKey = "Major", "major"
		} else if share >= 0.07 {
			impact, impactKey = "Moderate", "moderate"
		}
		b.Findings = append(b.Findings, Finding{Kind: key, Title: title, Values: strings.Join(values, ", ") + more, Why: why, Where: emails.where(t, cards), Impact: impact, ImpactKey: impactKey})
	}

	var open []string
	b.Messages, open = messages(c, r, exposedFacts(c, r), threshold)

	switch {
	case len(open) > 0 && contact != "":
		b.Headline = "A stranger could write a scam message that feels personal to you, and they know how to reach you directly."
	case len(open) > 0:
		b.Headline = "A stranger could write a scam message that feels personal to you, though they would have to reach you through social media."
	case contact != "":
		b.Headline = "Strangers can reach you directly, but there isn't enough public detail yet for a convincing personal scam."
	default:
		b.Headline = "Not much about you is public enough to build a convincing personal scam."
	}
	if r.Coverage < r.MinimumCoverage {
		b.Next = fmt.Sprintf("Only %d%% of the searches finished, so this is a minimum: the rest may hold more about you. Run the search again later for the full picture.", percent(r.Coverage))
	}

	name := accountNamer(cards)
	places := func(ids []string) []Place {
		out := []Place{}
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			kind, _ := sourceKind(cards[id].URL)
			out = append(out, Place{Name: name(id), Kind: kind, URL: cards[id].URL})
		}
		return out
	}
	covered := map[string]bool{}
	var cut *domain.RemediationOption
	if m := r.Remediation; m != nil && len(m.Options) > 0 {
		cut = &m.Options[0]
		for _, a := range cut.Actions {
			covered[bucketFor(a.Category).key] = true
		}
	}
	if contact != "" && !covered[contact] {
		b.Steps = append(b.Steps, emails.contactSteps(totals[contact], places)...)
		if cut != nil {
			for i := range b.Steps {
				b.Steps[i].Additional = true
			}
		}
	}
	if cut != nil {
		byBucket := map[string]*findingTotals{}
		bucketOrder := []string{}
		for _, a := range cut.Actions {
			bk := bucketFor(a.Category)
			t := byBucket[bk.key]
			if t == nil {
				t = &findingTotals{bucket: bk}
				byBucket[bk.key] = t
				bucketOrder = append(bucketOrder, bk.key)
			}
			if value := clean(a.Value); value != "" {
				t.add(a.Category, a.CandidateID, value, emails)
			}
		}
		for _, key := range bucketOrder {
			b.Steps = append(b.Steps, emails.hideSteps(byBucket[key], places)...)
		}
		before, _ := level(r, r.Remediation.PESBefore)
		after, _ := level(r, cut.PESAfter)
		_, from := shownScore(r, r.Remediation.PESBefore)
		_, to := shownScore(r, cut.PESAfter)
		from, to = strings.Split(from, " ")[0], strings.Split(to, " ")[0]
		change := fmt.Sprintf("lowers your score from %s to %s", from, to)
		if before != after {
			change = fmt.Sprintf("lowers your exposure from %s to %s (score %s to %s)", strings.ToLower(before), strings.ToLower(after), from, to)
		}
		closes := []string{}
		for _, id := range open {
			if cut.Support[id] < threshold {
				title := messageNames[id][0]
				if title == "" {
					title, _ = scenarioName(id)
				}
				closes = append(closes, strings.ToLower(title[:1])+title[1:])
			}
		}
		b.Outcome = "Hiding these details " + change
		if len(closes) > 0 {
			b.ScoreOutcome = b.Outcome + "."
			b.Outcome += ", and makes " + joinHuman(closes) + " hard to write"
		}
		b.Outcome += "."
	} else if len(open) == 0 && len(b.Steps) == 0 {
		b.Outcome = "Nothing urgent to hide right now. Check again if you post new personal details."
	}
	b.Stages = stages(r, cut)
	return b
}

// stages turns the report's severity targets into plain steps. A target that
// hides the same categories as the full plan adds nothing and is left out.
func stages(r domain.Report, cut *domain.RemediationOption) []Stage {
	m := r.Remediation
	if m == nil || r.Vector == "" {
		return nil
	}
	full := ""
	if cut != nil {
		full = strings.Join(cut.Categories, ",")
	}
	_, from := shownScore(r, m.PESBefore)
	from = strings.Split(from, " ")[0]
	var out []Stage
	for _, target := range m.Targets {
		o := target.Option
		if strings.Join(o.Categories, ",") == full {
			continue
		}
		titles := []string{}
		seen := map[string]bool{}
		values := map[string]bool{}
		for _, a := range o.Actions {
			bk := bucketFor(a.Category)
			if !seen[bk.key] {
				seen[bk.key] = true
				titles = append(titles, strings.ToLower(bk.title[:1])+bk.title[1:])
			}
			values[a.Category+"|"+strings.ToLower(clean(a.Value))] = true
		}
		_, to := shownScore(r, o.PESAfter)
		out = append(out, Stage{Level: target.Severity, Text: "Hide " + joinHuman(titles), Score: from + " → " + strings.Split(to, " ")[0], Details: len(values)})
	}
	return out
}

// unscoredFindings lists the details that were already found when the
// coverage gate blocks a score. It reuses the same buckets as a scored report
// but ranks direct contact first, never labels a detail's effect (no score
// was calculated), and gives one action without a score estimate. It exists so
// an incomplete search still tells the person what is public about them
// instead of showing nothing.
func unscoredFindings(facts []domain.Attribution, cards map[string]identity.ReviewCard, emails emailPlaces) ([]Finding, []Step, string) {
	totals := map[string]*findingTotals{}
	var order []string
	for _, f := range facts {
		value := clean(f.Value)
		if value == "" {
			continue
		}
		bk := bucketFor(f.Category)
		t := totals[bk.key]
		if t == nil {
			t = &findingTotals{bucket: bk}
			totals[bk.key] = t
			order = append(order, bk.key)
		}
		t.add(f.Category, f.CandidateID, value, emails)
	}
	// No Shapley values exist without a score, so rank direct contact first
	// and keep the natural bucket order after that.
	rank := map[string]int{}
	for i, b := range buckets {
		rank[b.key] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		ci, cj := totals[order[i]].bucket.contact, totals[order[j]].bucket.contact
		if ci != cj {
			return ci
		}
		return rank[order[i]] < rank[order[j]]
	})

	var findings []Finding
	contactKey := ""
	for _, key := range order {
		t := totals[key]
		if t.bucket.contact && contactKey == "" {
			contactKey = key
		}
		values := t.values
		more := ""
		if len(values) > 3 {
			more = fmt.Sprintf(" and %d more", len(values)-3)
			values = values[:3]
		}
		title := t.bucket.title
		if len(t.values) > 1 && t.bucket.plural != "" {
			title = t.bucket.plural
		}
		findings = append(findings, Finding{Kind: key, Title: title, Values: strings.Join(values, ", ") + more, Why: t.bucket.why, Where: emails.where(t, cards)})
		if len(findings) == 4 {
			break
		}
	}

	var steps []Step
	name := accountNamer(cards)
	places := func(ids []string) []Place {
		out := []Place{}
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			kind, _ := sourceKind(cards[id].URL)
			out = append(out, Place{Name: name(id), Kind: kind, URL: cards[id].URL})
		}
		return out
	}
	if contactKey != "" {
		steps = emails.contactSteps(totals[contactKey], places)
	}

	outcome := ""
	switch {
	case len(steps) > 0:
		outcome = "Hiding your contact details is worth doing first, even though the search is still too incomplete to estimate a score."
	case len(findings) > 0:
		outcome = "The search is incomplete so there's no score yet, but these details are already public."
	}
	return findings, steps, outcome
}

func pages(n int) string {
	if n == 1 {
		return "1 page"
	}
	return fmt.Sprintf("%d pages", n)
}

func them(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// messages says, for each kind of scam message, whether the public facts are
// enough to write it, and which facts a scammer would use. Messages that can
// be written come first; open lists their ids.
func messages(c domain.Case, r domain.Report, facts []domain.Attribution, threshold float64) (out []Message, open []string) {
	byCategoryValue, byValue := factTextures(c, r)
	for _, s := range r.Scenarios {
		names, ok := messageNames[s.ID]
		if !ok {
			title, hint := scenarioName(s.ID)
			names = [2]string{title, hint}
		}
		m := Message{ID: s.ID, Title: names[0], Description: names[1], Possible: s.Support >= threshold}
		if m.Possible {
			open = append(open, s.ID)
			m.Status = "Could be written now"
			hooks := []string{}
			met := map[string]bool{}
			for _, cat := range s.Met {
				met[cat] = true
			}
			seen := map[string]bool{}
			first := domain.Attribution{}
			haveFirst := false
			for _, f := range facts {
				value := clean(f.Value)
				k := f.Category + "|" + dedupeKey(f.Category, value, bucketFor(f.Category))
				if !met[f.Category] || value == "" || seen[k] || len(hooks) == 3 {
					continue
				}
				seen[k] = true
				hooks = append(hooks, value)
				if !haveFirst {
					first, haveFirst = f, true
				}
			}
			m.Why = "The details it needs are public."
			if len(hooks) > 0 {
				m.Why = messageWhy(s.ID, hooks)
				// Add the public sentence behind the strongest hook when there
				// is one. It is the person's own text, so it makes the warning
				// concrete instead of listing tags.
				t := textureFor(first.Category, clean(first.Value), byCategoryValue, byValue)
				if quote := quoteFragment(t.quote); quote != "" {
					m.Why += " A public page already says \u201c" + quote + "\u201d, which is the kind of detail such a message would lean on."
				}
			}
		} else {
			m.Status = "Hard to write yet"
			nouns := []string{}
			seen := map[string]bool{}
			for _, cat := range s.Missing {
				noun := missingNoun[cat]
				if noun == "" {
					noun = "your " + strings.ReplaceAll(cat, "_", " ")
				}
				if !seen[noun] {
					seen[noun] = true
					nouns = append(nouns, noun)
				}
			}
			m.Why = "A scammer doesn't know " + joinOr(nouns) + "."
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Possible && !out[j].Possible })
	return out, open
}

// exposedFacts lists the grounded facts a narrator may reference. With a
// score they carry their attribution; without one, because too few searches
// finished, they are read from the same eligible evidence, so the scam
// messages can still be shown: more searches can only add facts, not take
// these away.
//
// It also adds the confirmed derived clues. Those are the richest context the
// pipeline produces - roles, schools, events, interests, dates read from the
// person's own pages - and they are exactly what makes a pretext specific.
// Attributions only carry the players a Shapley game had room for, so using
// only those would hand the narrator a small fraction of the corpus.
func exposedFacts(c domain.Case, r domain.Report) []domain.Attribution {
	out := []domain.Attribution{}
	seen := map[string]bool{}
	add := func(a domain.Attribution) {
		value := strings.ToLower(strings.TrimSpace(a.Value))
		if value == "" {
			return
		}
		key := a.Category + "|" + value
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, a)
	}
	if r.Attributions != nil {
		for _, f := range r.Attributions.Facts {
			if f.Source != "account" {
				add(f)
			}
		}
	} else {
		byID := map[string]domain.Evidence{}
		for _, e := range c.Evidence {
			byID[e.ID] = e
		}
		for _, id := range scoredIDs(r) {
			if e, ok := byID[id]; ok {
				add(domain.Attribution{ID: e.ID, CandidateID: e.CandidateID, Category: e.Type, Value: e.Value, Source: "observed"})
			}
		}
	}
	for _, f := range r.DerivedFacts {
		add(domain.Attribution{CandidateID: f.CandidateID, Category: f.Category, Value: f.Value, Source: "derived", EvidenceIDs: f.EvidenceIDs})
	}
	return out
}

// publicFigureDetails is how many widely published details mark someone as
// in the public eye, for whom the usual advice to hide details does not fit,
// even without a confirmed encyclopedia or news page about them.
const publicFigureDetails = 3

// publicNote tells a person in the public eye that their published details
// are left out, and that their risk lies in what is not widely known and in
// people pretending to be them.
func publicNote(sites []string, widely map[string]string) string {
	values := make([]string, 0, len(widely))
	for _, v := range widely {
		values = append(values, v)
	}
	sort.Strings(values)
	if len(values) > 2 {
		values = values[:2]
	}
	var lead string
	switch {
	case len(sites) > 0 && len(values) > 0:
		lead = fmt.Sprintf("You appear on %s. Details published there, such as %s, are known to everyone,", joinHuman(sites), joinHuman(values))
	case len(sites) > 0:
		lead = fmt.Sprintf("You appear on %s. Details published there are known to everyone,", joinHuman(sites))
	default:
		lead = fmt.Sprintf("%d details about you, such as %s, are already published on encyclopedia or news sites. They are known to everyone,", len(widely), joinHuman(values))
	}
	return lead + " so they don't make a scam message sound like it comes from someone you know, and they aren't counted here. Hiding them won't help. For someone in the public eye, the risk is in details that are not widely known, and in people pretending to be you: say publicly which accounts and numbers you really use, and that you never ask for money, codes or payment changes in a message."
}

// shownScore is the score as a reader sees it: one decimal out of 10 for
// PES 1.0, a whole number out of 100 for the experimental formula.
func shownScore(r domain.Report, score float64) (float64, string) {
	if r.Vector != "" {
		v := math.Round(score*10) / 10
		return v, strconv.FormatFloat(v, 'f', 1, 64) + " out of 10"
	}
	v := math.Floor(score + 0.5)
	return v, strconv.Itoa(int(v)) + " out of 100"
}

// scoredIDs are the observed evidence IDs the score counts. Reports from
// before ScoredIDs existed carry them in the discoverability dimension.
func scoredIDs(r domain.Report) []string {
	if r.ScoredIDs != nil {
		return r.ScoredIDs
	}
	return r.Dimensions["discoverability"].EvidenceIDs
}
