package report

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/curation"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/instagram"
)

// PostReading summarises what the subject's own posts and collected pages
// reveal, by kind of detail, for the person to read in plain words.
type PostReading struct {
	// Status says how many posts, captions and pages were read, and by what.
	Status string      `json:"status"`
	Groups []PostGroup `json:"groups"`
	// Unused counts the details read but judged too vague to help a
	// scammer; they are kept in the snapshot.
	Unused int `json:"unused"`
}

// PostGroup is one kind of detail, such as the places the person went.
type PostGroup struct {
	Kind  string     `json:"kind"`
	Title string     `json:"title"`
	Items []PostItem `json:"items"`
}

// PostItem is one detail and the posts it came from.
type PostItem struct {
	Value    string `json:"value"`
	Relation string `json:"relation,omitempty"`
	// Kind groups a person's stated tie so a reader does not depend on the
	// caption's wording: family, partner, friend, colleague or other. It is
	// empty for details that are not people.
	Kind string `json:"kind,omitempty"`
	// Aliases are the other names and handles the posts used for this same
	// person, such as "@asherhikaru" for "Asher".
	Aliases []string `json:"aliases,omitempty"`
	Use     string   `json:"use,omitempty"`
	Quote   string   `json:"quote,omitempty"`
	Posts   int      `json:"posts"`
	URL     string   `json:"url"`
	// Date is the most recent post that named the detail; FirstDate and
	// LastDate bound every post that named it, so a detail seen over years
	// reads as a range. DateStatus is "derived" when the day was read from a
	// shortcode rather than stated by the platform.
	Date       string `json:"date,omitempty"`
	FirstDate  string `json:"first_date,omitempty"`
	LastDate   string `json:"last_date,omitempty"`
	DateStatus string `json:"date_status,omitempty"`
	// EvidenceIDs are the caption facts the row was read from.
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

var postTitles = map[string]string{
	domain.CaptionPlace:        "Places you went",
	domain.CaptionPerson:       "People close to you",
	domain.CaptionEvent:        "Events you took part in",
	domain.CaptionOrganization: "Groups you belong to",
	domain.CaptionSchool:       "Schools",
	domain.CaptionWorkplace:    "Where you work",
	domain.CaptionHobby:        "Hobbies",
	domain.CaptionPlan:         "Plans you shared",
	domain.CaptionRoutine:      "Routines you shared",
}

// maxPostItems keeps each group readable; the snapshot keeps every detail.
const maxPostItems = 8

// personRelationRank orders the words a caption uses for a person. Family ties
// are the most specific, then a partner, then a friend, then a bare tag: when
// the same person is described twice ("Asher" as a partner from one outing and
// as a child from "Asher didn't get the memo"), the more specific one wins.
func personRelationRank(relation string) int {
	if relation == "" {
		return -1
	}
	switch {
	case familyRelation.MatchString(relation):
		return 3
	case partnerRelation.MatchString(relation):
		return 2
	case friendRelation.MatchString(relation):
		return 1
	}
	return 0
}

var (
	// Whole words only: a bare "person" tag is not a "son".
	familyRelation  = regexp.MustCompile(`(?i)\b(?:child(?:ren)?|sons?|daughters?|bab(?:y|ies)|anak|putra|putri|bayi|parents?|mothers?|fathers?|moms?|dads?|ibu|ayah|ortu|siblings?|brothers?|sisters?|kakak|adik)\b`)
	partnerRelation = regexp.MustCompile(`(?i)\b(?:partners?|spouses?|husbands?|wives|wife|boyfriends?|girlfriends?|suami|istri|pacar)\b`)
	friendRelation  = regexp.MustCompile(`(?i)\b(?:friends?|best ?friends?|teman|sahabat|colleagues?|co-?workers?)\b`)
	// spouseContext is wording only a married couple's own posts carry: an
	// anniversary, a prewedding, "couplelife", or "paksu" for a husband. A
	// guest's "happy wedding" caption does not mark the person it tags.
	spouseContext = regexp.MustCompile(`(?i)wedding\s*anniversar(?:y|ies)|pre-?wedding|prewed\b|#?couplelife|\bpaksu\b|\bsuami(?:ku|mu|nya)?\b|\bistri(?:ku|mu|nya)?\b|\bhubby\b|\bhusband\b|\bwife\b`)
	// childContext is wording that names someone as the subject's own child.
	// Only the possessive forms count: a bare "anak" is also "anak kucing" or
	// "anak sekolah", and a model often copies the name or handle but leaves
	// the tie as a bare "person".
	childContext = regexp.MustCompile(`(?i)\b(?:anak(?:ku|nya|mu)|putra(?:ku|nya|mu)|putri(?:ku|nya|mu)|bayi(?:ku|nya|mu)|bab(?:y|ies)(?:nya|ku|mu)|(?:my|our)\s+(?:sons?|daughters?|child(?:ren)?|bab(?:y|ies)))\b`)
)

// relationWindow bounds how far from the name the tie may sit. A short caption
// names both in one sentence; a long one should not lend a child word from
// another part of the text to every tagged friend.
const relationWindow = 240

// nearContext reports whether token appears whole in text with re matching
// within relationWindow characters of it, so "Ana" does not borrow wording
// about "banana" and a name in one corner of a long caption does not borrow a
// detail from another.
func nearContext(text, token string, re *regexp.Regexp) bool {
	token = strings.TrimSpace(token)
	if len(token) < 3 {
		return false
	}
	whole, err := regexp.Compile(`(?i)(?:^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(token) + `(?:[^\p{L}\p{N}_]|$)`)
	if err != nil {
		return false
	}
	for _, loc := range whole.FindAllStringIndex(text, 3) {
		lo := loc[0] - relationWindow
		if lo < 0 {
			lo = 0
		}
		hi := loc[1] + relationWindow
		if hi > len(text) {
			hi = len(text)
		}
		if re.MatchString(text[lo:hi]) {
			return true
		}
	}
	return false
}

// personLetters reduces a name or an @handle to lowercase letters, so "Asher"
// and "@asherhikaru" can be compared as the same person.
func personLetters(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// factDate is the day the post a caption fact came from was published, and
// whether that day was derived rather than stated. An older snapshot stored no
// date on the fact, but an Instagram post's permalink still carries the
// publication time in its shortcode.
func factDate(f domain.CaptionFact, statuses map[string]string) (string, bool) {
	at, derived := f.PublishedAt, false
	if at == "" {
		if fromURL, ok := instagram.PublishedAtFromURL(f.PostURL); ok {
			at, derived = fromURL, true
		}
	} else if statuses[f.PostURL] == "DERIVED" {
		derived = true
	}
	if len(at) >= 10 {
		return at[:10], derived
	}
	return "", false
}

// appendUnique adds a value once, so two posts that use the same handle do not
// list it twice.
func appendUnique(list []string, value string) []string {
	for _, have := range list {
		if strings.EqualFold(have, value) {
			return list
		}
	}
	return append(list, value)
}

// identityKind groups a self-stated name, which is identity material rather
// than a detail about someone close to the subject.
const identityKind = "identity"

// postEntry is one detail while it is still being gathered: the item shown to
// the reader, the posts that named it, and the accounts it was read from.
type postEntry struct {
	item     PostItem
	posts    map[string]bool
	accounts map[string]bool
}

// confirmedIDs is the set of candidates the operator marked as the subject.
func confirmedIDs(c domain.Case) map[string]bool {
	confirmed := map[string]bool{}
	for _, cand := range c.Candidates {
		confirmed[cand.ID] = cand.Decision == "CONFIRM"
	}
	return confirmed
}

// dateStatuses maps a post URL to the timestamp_status the post was stored
// with, so a date read from a shortcode is not shown as a stated one.
func dateStatuses(c domain.Case) map[string]string {
	out := map[string]string{}
	for _, e := range c.Evidence {
		if e.Status != "OBSERVED" || e.SupersededBy != "" {
			continue
		}
		var raw struct {
			URL    string `json:"url"`
			Status string `json:"timestamp_status"`
		}
		if json.Unmarshal([]byte(e.Value), &raw) == nil && raw.URL != "" {
			out[raw.URL] = raw.Status
		}
	}
	return out
}

// readGroups gathers every curated caption fact of the confirmed accounts by
// kind. The posts reading and the person entities both use it, so the graph
// and the report agree on how people are named and merged.
func readGroups(c domain.Case) (map[string]map[string]*postEntry, int) {
	confirmed := confirmedIDs(c)
	statuses := dateStatuses(c)
	unused := 0
	groups := map[string]map[string]*postEntry{}
	// A relation is judged against every post that names the person, not just
	// the caption one reading quoted: the wedding and anniversary posts name a
	// husband even when the model never read them.
	evidenceText := make([]string, 0, len(c.Evidence))
	for _, e := range c.Evidence {
		if e.SupersededBy == "" && e.Status == "OBSERVED" && e.Value != "" {
			evidenceText = append(evidenceText, strings.ToLower(e.Value))
		}
	}
	spouseSeen := map[string]bool{}
	spouseContextFor := func(value string) bool {
		key := strings.ToLower(strings.TrimSpace(value))
		if found, ok := spouseSeen[key]; ok {
			return found
		}
		found := false
		if token := strings.TrimPrefix(key, "@"); len(token) >= 3 {
			// Match the name or handle as a whole word: "@ana" must not match
			// "banana", and "Dina" must not match "Dinar".
			re, err := regexp.Compile(`(?i)(?:^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(key) + `(?:[^\p{L}\p{N}_]|$)`)
			if err == nil {
				for _, text := range evidenceText {
					if re.MatchString(text) && spouseContext.MatchString(text) {
						found = true
						break
					}
				}
			}
		}
		spouseSeen[key] = found
		return found
	}
	childSeen := map[string]bool{}
	childContextFor := func(value string) bool {
		key := strings.ToLower(strings.TrimSpace(value))
		if found, ok := childSeen[key]; ok {
			return found
		}
		found := false
		if token := strings.TrimPrefix(key, "@"); len(token) >= 3 {
			for _, text := range evidenceText {
				if nearContext(text, token, childContext) {
					found = true
					break
				}
			}
		}
		childSeen[key] = found
		return found
	}
	// relationRank promotes a partner reading to a marriage when the posts
	// that name that person include a wedding or anniversary, so "bapak" read
	// from one travel caption does not leave a husband labelled as a father.
	relationRank := func(relation, value string) int {
		rank := personRelationRank(relation)
		if rank == 2 && spouseContextFor(value) {
			return 4
		}
		return rank
	}
	absorb := func(f domain.CaptionFact) {
		// The owner's own name, read from a caption such as "I'm Haikal
		// Satrio Dewandaru", is identity material used to widen the next
		// search, not a person close to them. Show it on its own so the
		// report says the subject's own posts named them.
		kind := f.Kind
		if f.Kind == domain.CaptionPerson && domain.SelfRelation(f.Relation) {
			kind = identityKind
		}
		key := strings.ToLower(strings.Join(strings.Fields(f.Value), " "))
		if groups[kind] == nil {
			groups[kind] = map[string]*postEntry{}
		}
		e, ok := groups[kind][key]
		if !ok {
			date, derived := factDate(f, statuses)
			e = &postEntry{item: PostItem{Value: f.Value, Relation: f.Relation, Use: f.Use, Quote: f.Quote, URL: f.PostURL, Date: date, FirstDate: date, LastDate: date}, posts: map[string]bool{}, accounts: map[string]bool{}}
			if derived {
				e.item.DateStatus = "derived"
			}
			groups[kind][key] = e
		}
		// Dates bound every post that named the detail, not just the one the
		// quote came from: "kyoto" seen in 2022 and again last month is a
		// recurring place, and its age is the latest sighting.
		if date, derived := factDate(f, statuses); date != "" {
			if derived {
				e.item.DateStatus = "derived"
			}
			if e.item.FirstDate == "" || date < e.item.FirstDate {
				e.item.FirstDate = date
			}
			if date > e.item.LastDate {
				e.item.LastDate, e.item.Date = date, date
			}
		}
		if f.EvidenceID != "" {
			e.item.EvidenceIDs = appendUnique(e.item.EvidenceIDs, f.EvidenceID)
		}
		e.accounts[f.CandidateID] = true
		// A model reading says more than a bare tag; prefer its words. For a
		// person, a more specific relation wins even when the words differ:
		// the family tie outranks a partner guess made from one outing.
		switch {
		case kind == domain.CaptionPerson && f.Relation != "" && relationRank(f.Relation, f.Value) > relationRank(e.item.Relation, e.item.Value):
			e.item.Relation, e.item.Use, e.item.Quote = f.Relation, f.Use, f.Quote
		case f.Source == domain.CaptionFromModel && e.item.Use == "" &&
			(kind != domain.CaptionPerson || relationRank(f.Relation, f.Value) >= relationRank(e.item.Relation, e.item.Value)):
			e.item.Relation, e.item.Use, e.item.Quote = f.Relation, f.Use, f.Quote
		}
		e.posts[f.PostURL] = true
	}
	for _, raw := range c.CaptionFacts {
		if !confirmed[raw.CandidateID] {
			continue
		}
		if !raw.Useful {
			unused++
			continue
		}
		for _, f := range curation.Facts(raw) {
			if !curation.Curated(f) {
				unused++
				continue
			}
			absorb(f)
		}
	}
	// One person named both ways in the posts ("Asher" and "@asherhikaru") is
	// one row: fold a handle into the name it spells out and keep the more
	// specific relation.
	if entries := groups[domain.CaptionPerson]; len(entries) > 0 {
		// A bare tag ("person") says no tie, but the post that names the
		// person may still call the baby "anak" or "babynya". Read that tie
		// before folding handles, so the row that spells the name out keeps
		// the more specific relation. A stated tie is never overridden.
		for _, e := range entries {
			if domain.PersonRelationKind(e.item.Relation) == "" && childContextFor(e.item.Value) {
				e.item.Relation = "anak"
			}
		}
		mergeHandles(entries, relationRank)
		for _, e := range entries {
			e.item.Kind = domain.PersonRelationKind(e.item.Relation)
		}
	}
	return groups, unused
}

// mergeHandles folds a handle into the name it spells out, whether the handle
// starts with the name or ends with it ("hieronimusrudy" for "Rudy"), so one
// person is one row.
func mergeHandles(entries map[string]*postEntry, relationRank func(relation, value string) int) {
	named := map[string]*postEntry{}
	for key, e := range entries {
		if strings.HasPrefix(key, "@") {
			continue
		}
		if n := personLetters(e.item.Value); len(n) >= 4 {
			named[n] = e
		}
	}
	for key, e := range entries {
		if !strings.HasPrefix(key, "@") {
			continue
		}
		h := personLetters(key)
		match := ""
		for name := range named {
			// A full handle that spells the name out ("asherhikaru" for
			// "Asher") names the same person; a handle that only starts with
			// it ("dinarp" for "Dina") may be someone else.
			prefix := strings.HasPrefix(h, name) && len(h)-len(name) >= 3
			suffix := strings.HasSuffix(h, name) && len(h)-len(name) >= 3
			if h == name || prefix || suffix {
				if len(name) > len(match) {
					match = name
				}
			}
		}
		if match == "" {
			continue
		}
		target := named[match]
		for url := range e.posts {
			target.posts[url] = true
		}
		for account := range e.accounts {
			target.accounts[account] = true
		}
		target.item.EvidenceIDs = append(target.item.EvidenceIDs, e.item.EvidenceIDs...)
		if relationRank(e.item.Relation, e.item.Value) > relationRank(target.item.Relation, target.item.Value) {
			target.item.Relation, target.item.Use, target.item.Quote = e.item.Relation, e.item.Use, e.item.Quote
		}
		if alias := strings.TrimSpace(e.item.Value); alias != "" {
			target.item.Aliases = appendUnique(target.item.Aliases, alias)
		}
		if e.item.FirstDate != "" && (target.item.FirstDate == "" || e.item.FirstDate < target.item.FirstDate) {
			target.item.FirstDate = e.item.FirstDate
		}
		if e.item.LastDate > target.item.LastDate {
			target.item.LastDate, target.item.Date = e.item.LastDate, e.item.LastDate
		}
		if e.item.DateStatus == "derived" {
			target.item.DateStatus = "derived"
		}
		if !strings.Contains(strings.ToLower(target.item.Value), strings.ToLower(e.item.Value)) {
			target.item.Value += " (" + e.item.Value + ")"
		}
		delete(entries, key)
	}
}

// Posts summarises the details read from the confirmed profiles' posts and
// collected pages. It returns nil when no posts or pages were read.
func Posts(c domain.Case) *PostReading {
	confirmed := confirmedIDs(c)
	if len(c.CaptionReads) == 0 && len(c.CaptionFacts) == 0 {
		return nil
	}
	groups, unused := readGroups(c)
	out := &PostReading{Groups: []PostGroup{}, Unused: unused}
	for _, kind := range append([]string{identityKind}, domain.CaptionKinds...) {
		entries := groups[kind]
		if len(entries) == 0 {
			continue
		}
		title := postTitles[kind]
		if kind == identityKind {
			title = "Your own name in your posts"
		}
		g := PostGroup{Kind: kind, Title: title}
		for _, e := range entries {
			e.item.Posts = len(e.posts)
			g.Items = append(g.Items, e.item)
		}
		sort.SliceStable(g.Items, func(i, j int) bool {
			if g.Items[i].Posts != g.Items[j].Posts {
				return g.Items[i].Posts > g.Items[j].Posts
			}
			return g.Items[i].Value < g.Items[j].Value
		})
		if len(g.Items) > maxPostItems {
			g.Items = g.Items[:maxPostItems]
		}
		out.Groups = append(out.Groups, g)
	}
	out.Status = readingStatus(c, confirmed)
	return out
}

// Person is one person close to the subject, gathered from the confirmed
// accounts' caption facts: the names used for them, the tie the posts state,
// and when they were last named.
type Person struct {
	Name        string   `json:"name"`
	Relation    string   `json:"relation,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	Aliases     []string `json:"aliases,omitempty"`
	FirstDate   string   `json:"first_date,omitempty"`
	LastDate    string   `json:"last_date,omitempty"`
	Posts       int      `json:"posts"`
	URL         string   `json:"url,omitempty"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
	Accounts    []string `json:"accounts,omitempty"`
}

// People returns every person read from the confirmed accounts' own posts,
// most-posted first. The report shows the top few; the graph needs them all.
func People(c domain.Case) []Person {
	groups, _ := readGroups(c)
	var out []Person
	for _, e := range groups[domain.CaptionPerson] {
		accounts := make([]string, 0, len(e.accounts))
		for id := range e.accounts {
			accounts = append(accounts, id)
		}
		sort.Strings(accounts)
		evidence := append([]string(nil), e.item.EvidenceIDs...)
		sort.Strings(evidence)
		out = append(out, Person{Name: e.item.Value, Relation: e.item.Relation, Kind: e.item.Kind, Aliases: e.item.Aliases, FirstDate: e.item.FirstDate, LastDate: e.item.LastDate, Posts: len(e.posts), URL: e.item.URL, EvidenceIDs: evidence, Accounts: accounts})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Posts != out[j].Posts {
			return out[i].Posts > out[j].Posts
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// readingStatus says, for the latest reading of each confirmed profile, how
// many posts or pages were collected and how many were read. A candidate has
// at most one latest posts read and one latest pages read, so both are shown.
func readingStatus(c domain.Case, confirmed map[string]bool) string {
	type key struct{ candidate, source string }
	latest := map[key]domain.CaptionRead{}
	var order []key
	for _, r := range c.CaptionReads {
		if !confirmed[r.CandidateID] {
			continue
		}
		source := r.Source
		if source == "" {
			source = "posts"
		}
		k := key{r.CandidateID, source}
		if _, ok := latest[k]; !ok {
			order = append(order, k)
		}
		latest[k] = r
	}
	read := map[string]bool{}
	pagesRead := map[string]bool{}
	for _, r := range c.CaptionReads {
		for _, u := range r.ReadPosts {
			read[u] = true
		}
		for _, id := range r.ReadEvidence {
			pagesRead[id] = true
		}
	}
	// The read counts are kept across all profiles, so each kind of reading is
	// summed into one sentence instead of one sentence per profile.
	type tally struct{ collected, profiles int }
	var posts, pages, skippedPosts, skippedPages tally
	unfinished := false
	for _, k := range order {
		r := latest[k]
		t := &posts
		switch {
		case k.source == "pages" && r.Status == "SKIPPED":
			t = &skippedPages
		case k.source == "pages":
			t = &pages
		case r.Status == "SKIPPED":
			t = &skippedPosts
		}
		t.collected += r.Posts
		t.profiles++
		if r.Status == "PARTIAL" || r.Status == "FAILED" {
			unfinished = true
		}
	}
	from := func(t tally) string {
		if t.profiles > 1 {
			return fmt.Sprintf(" from %d profiles", t.profiles)
		}
		return ""
	}
	var parts []string
	if posts.profiles > 0 {
		parts = append(parts, fmt.Sprintf("%s collected%s; the local model has read %s in total.", plural(posts.collected, "post"), from(posts), plural(len(read), "caption")))
	}
	if skippedPosts.profiles > 0 {
		parts = append(parts, fmt.Sprintf("%s collected%s; only their places and tagged accounts were read, because no local model is set up.", plural(skippedPosts.collected, "post"), from(skippedPosts)))
	}
	if pages.profiles > 0 {
		parts = append(parts, fmt.Sprintf("%s collected about this person%s; the local model has read %s.", plural(pages.collected, "page"), from(pages), plural(len(pagesRead), "page")))
	}
	if skippedPages.profiles > 0 {
		parts = append(parts, fmt.Sprintf("%s collected about this person%s; the pages were not read, because no local model is set up.", plural(skippedPages.collected, "page"), from(skippedPages)))
	}
	if unfinished {
		parts = append(parts, "Run Deep Search again to read the rest.")
	}
	return strings.Join(parts, " ")
}
