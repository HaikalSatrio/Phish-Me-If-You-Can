package report

import (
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
	// reads as a range.
	Date      string `json:"date,omitempty"`
	FirstDate string `json:"first_date,omitempty"`
	LastDate  string `json:"last_date,omitempty"`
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
)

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

// factDate is the day the post a caption fact came from was published. An
// older snapshot stored no date on the fact, but an Instagram post's permalink
// still carries the publication time in its shortcode.
func factDate(f domain.CaptionFact) string {
	at := f.PublishedAt
	if at == "" {
		if derived, ok := instagram.PublishedAtFromURL(f.PostURL); ok {
			at = derived
		}
	}
	if len(at) >= 10 {
		return at[:10]
	}
	return ""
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

// Posts summarises the details read from the confirmed profiles' posts and
// collected pages. It returns nil when no posts or pages were read.
func Posts(c domain.Case) *PostReading {
	confirmed := map[string]bool{}
	for _, cand := range c.Candidates {
		confirmed[cand.ID] = cand.Decision == "CONFIRM"
	}
	if len(c.CaptionReads) == 0 && len(c.CaptionFacts) == 0 {
		return nil
	}
	out := &PostReading{Groups: []PostGroup{}}
	type entry struct {
		item  PostItem
		posts map[string]bool
	}
	groups := map[string]map[string]*entry{}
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
			groups[kind] = map[string]*entry{}
		}
		e, ok := groups[kind][key]
		if !ok {
			date := factDate(f)
			e = &entry{item: PostItem{Value: f.Value, Relation: f.Relation, Use: f.Use, Quote: f.Quote, URL: f.PostURL, Date: date, FirstDate: date, LastDate: date}, posts: map[string]bool{}}
			groups[kind][key] = e
		}
		// Dates bound every post that named the detail, not just the one the
		// quote came from: "kyoto" seen in 2022 and again last month is a
		// recurring place, and its age is the latest sighting.
		if date := factDate(f); date != "" {
			if e.item.FirstDate == "" || date < e.item.FirstDate {
				e.item.FirstDate = date
			}
			if date > e.item.LastDate {
				e.item.LastDate, e.item.Date = date, date
			}
		}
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
			out.Unused++
			continue
		}
		for _, f := range curation.Facts(raw) {
			if !curation.Curated(f) {
				out.Unused++
				continue
			}
			absorb(f)
		}
	}
	// One person named both ways in the posts ("Asher" and "@asherhikaru") is
	// one row: fold the handle into the name it spells out and keep the more
	// specific relation.
	mergeHandles := func(entries map[string]*entry) {
		named := map[string]*entry{}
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
				if h == name || (strings.HasPrefix(h, name) && len(h)-len(name) >= 3) {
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
			if !strings.Contains(strings.ToLower(target.item.Value), strings.ToLower(e.item.Value)) {
				target.item.Value += " (" + e.item.Value + ")"
			}
			delete(entries, key)
		}
	}
	for _, kind := range append([]string{identityKind}, domain.CaptionKinds...) {
		entries := groups[kind]
		if len(entries) == 0 {
			continue
		}
		if kind == domain.CaptionPerson {
			mergeHandles(entries)
			for _, e := range entries {
				e.item.Kind = domain.PersonRelationKind(e.item.Relation)
			}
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
