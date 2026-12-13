package webui

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
)

// Relevance is a review aid that orders candidates by how many search clues
// their own public text repeats. It never decides identity: a likely result
// still needs the operator's decision, and an unlikely one may still be the
// subject.
type Relevance struct {
	Level   string   `json:"level"`
	Reasons []string `json:"reasons"`
}

// Words such as "University" or "Program" appear on many unrelated pages, so
// a clue matches on its full phrase or on one of its distinctive words.
var genericClueWords = map[string]bool{
	"university": true, "universitas": true, "institute": true, "institut": true, "school": true, "sekolah": true,
	"college": true, "program": true, "programme": true, "department": true, "faculty": true, "fakultas": true,
	"jurusan": true, "prodi": true, "studi": true, "study": true, "studies": true, "lab": true, "laboratory": true,
	"center": true, "centre": true, "the": true, "of": true, "and": true, "dan": true, "for": true, "inc": true,
	"ltd": true, "tbk": true, "company": true, "group": true, "indonesia": true, "head": true, "deputy": true,
	"science": true, "sciences": true, "computer": true, "technology": true, "teknologi": true, "informatika": true,
}

func words(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}), " ")
}

func hasPhrase(haystack, phrase string) bool {
	phrase = words(phrase)
	return phrase != "" && strings.Contains(haystack, " "+phrase+" ")
}

// clueMatch returns the clue text a page repeats, or "".
func clueMatch(haystack, clue string) string {
	if hasPhrase(haystack, clue) {
		return clue
	}
	for _, word := range strings.Fields(words(clue)) {
		if len([]rune(word)) >= 4 && !genericClueWords[word] && strings.Contains(haystack, " "+word+" ") {
			return word
		}
	}
	return ""
}

func relevance(c domain.Case) map[string]Relevance {
	out := map[string]Relevance{}
	name := c.Target.Name
	var clues []string
	company := ""
	if c.Search != nil {
		if c.Search.Name != "" {
			name = c.Search.Name
		}
		company = c.Search.Company
		clues = append(clues, c.Search.Company)
		// A page may spell an abbreviated affiliation out in full ("Bina
		// Nusantara" for "Binus"), so repeat the same spellings the collection
		// searched for.
		clues = append(clues, collector.CompanyAliases(c.Search.Company)...)
		clues = append(clues, c.Search.Organizations...)
	}
	seedSites := collector.CompanySites(company, 2)
	confirmedSites, confirmedPages := map[string]bool{}, map[string]bool{}
	for _, p := range c.Candidates {
		if p.Decision == "CONFIRM" {
			if site := collector.SiteScope(p.ProfileURL); site != "" {
				confirmedSites[site] = true
			}
			confirmedPages[pageKey(p.ProfileURL)] = true
		}
	}
	text := map[string]*strings.Builder{}
	raw := map[string][]string{}
	// Fields are kept apart by "|" so the end of one value and the start of
	// the next cannot form a phrase such as "mira mira".
	for _, p := range c.Candidates {
		b := &strings.Builder{}
		b.WriteString(" | " + words(p.DisplayName) + " | " + words(p.Label) + " | " + words(p.Company) + " | ")
		text[p.ID] = b
		raw[p.ID] = []string{p.DisplayName, p.Label}
	}
	for _, e := range c.Evidence {
		b := text[e.CandidateID]
		if b == nil || e.Status != "OBSERVED" || e.SupersededBy != "" {
			continue
		}
		switch e.Type {
		case "page_links", "profile_links", "indexed_url", "instagram_collection", "page_account":
			continue
		}
		b.WriteString(words(e.Value) + " | ")
		raw[e.CandidateID] = append(raw[e.CandidateID], e.Value)
	}
	name = collector.MatchName(name)
	oneWord := len(strings.Fields(name)) == 1
	// What the pages already marked as the subject's call themselves: their
	// full names ("Haikal Satrio" for a search on "Haikal") and usernames. A
	// page that repeats one of them is far more likely the same person than a
	// page that only shares a first name.
	ownNames, ownHandles := confirmedIdentity(c, raw, name)
	searched := searchedPage(c)
	// A search on a username ("msbreewc") has no first name to tell people
	// apart by; only a search on a person's name does.
	personSearch := name != "" && searched == "" && !ownHandles[letters(name)] && (c.Search == nil || c.Search.Username == "")
	for _, p := range c.Candidates {
		haystack := text[p.ID].String()
		r := Relevance{Reasons: []string{}}
		named := name != "" && hasPhrase(haystack, name)
		longer := ""
		if named && oneWord && !mentionsOneWordName(raw[p.ID], name) {
			// "Haikal Satrio" for "Haikal": maybe the subject's own full
			// name, maybe someone else's, so it is worth a look but not more.
			named = false
			longer = longerName(raw[p.ID], name)
		}
		handle := pageHandle(p.ProfileURL, p.Username)
		context := false
		partial := ""
		if p.DiscoveryBasis == addedBasis {
			named, context = true, true
			r.Reasons = append(r.Reasons, "You added this page as yours")
		}
		if searched != "" && (pageKey(p.ProfileURL) == searched || handle != "" && handle == searched) {
			named, context = true, true
			r.Reasons = append(r.Reasons, "The page or username you searched for")
		}
		own := ""
		for _, full := range ownNames {
			if hasPhrase(haystack, full) || handle != "" && strings.Contains(handle, letters(full)) {
				own = full
				break
			}
		}
		switch {
		case own != "" && p.Decision != "CONFIRM":
			named, context = true, true
			r.Reasons = append(r.Reasons, "Same full name as a page you marked as you: "+own)
		case named:
			r.Reasons = append(r.Reasons, "Mentions the name "+name)
		case longer != "":
			partial = longer
			r.Reasons = append(r.Reasons, "Mentions "+name+" as part of a longer name: "+longer)
		default:
			if partial = partialName(haystack, name); partial != "" {
				r.Reasons = append(r.Reasons, "Mentions part of the name: "+partial)
			}
		}
		if handle != "" && p.Decision != "CONFIRM" && ownHandles[handle] {
			named, context = true, true
			r.Reasons = append(r.Reasons, "Same username as a page you marked as you")
		} else if key := letters(name); !named && partial == "" && handle != "" && len(key) >= 4 && strings.Contains(handle, key) {
			partial = handle
			r.Reasons = append(r.Reasons, "Username "+handle+" contains "+name)
		}
		seen := map[string]bool{}
		for _, clue := range clues {
			if strings.TrimSpace(clue) == "" {
				continue
			}
			if match := clueMatch(haystack, clue); match != "" && !seen[strings.ToLower(match)] {
				seen[strings.ToLower(match)] = true
				context = true
				r.Reasons = append(r.Reasons, "Mentions "+match)
			}
		}
		if site := collector.SiteScope(p.ProfileURL); site != "" && confirmedSites[site] && !sharedSite(site) && p.Decision != "CONFIRM" {
			context = true
			r.Reasons = append(r.Reasons, "Same website as a confirmed page ("+site+")")
		}
		// A page published on the affiliation's own institution domain repeats
		// the company clue by its address. That is a review clue only: a
		// student directory lists many people, so identity still needs review.
		if host := collector.SiteScope(p.ProfileURL); host != "" {
			for _, domain := range seedSites {
				if host == domain || strings.HasSuffix(host, "."+domain) {
					context = true
					r.Reasons = append(r.Reasons, "Published on the affiliation's domain ("+domain+")")
					break
				}
			}
		}
		if p.LinkedFrom != "" && confirmedPages[pageKey(p.LinkedFrom)] {
			context = true
			r.Reasons = append(r.Reasons, "Linked from a confirmed page")
		}
		if !named && oneWord {
			if full, ok := profile.NameFromTitle(p.ProfileURL, p.Label); ok && strings.HasPrefix(words(full), words(name)+" ") {
				named = true
				r.Reasons = append(r.Reasons, "Profile title expands the supplied first name to "+full+"; ownership still needs review")
			}
		}
		// Once the subject's own full name is known, a page that shows a
		// different full name with the same first name ("Haikal Goffar" for
		// "Haikal Satrio") is about someone else.
		other := ""
		if len(ownNames) > 0 && personSearch && own == "" && p.Decision != "CONFIRM" && p.DiscoveryBasis != addedBasis && !(searched != "" && pageKey(p.ProfileURL) == searched) && !ownHandles[handle] {
			other = otherPerson(p, raw[p.ID], name, ownNames)
		}
		switch {
		case other != "":
			r.Level = "unlikely"
			r.Reasons = append([]string{"Shows someone else's full name: " + other + " (yours is " + ownNames[0] + ")"}, r.Reasons...)
		case named && context:
			r.Level = "likely"
		case named || context || partial != "":
			// Part of a long name, such as the first two of four words on a
			// profile that shortens the name, is worth a look but never
			// counts as likely on its own.
			r.Level = "possible"
		default:
			r.Level = "unlikely"
			r.Reasons = append(r.Reasons, "Repeats neither the full name nor the context clues")
		}
		out[p.ID] = r
	}
	return out
}

// partialName returns two words of a name of three or more words, in their
// order, that the page shows side by side ("Mira Anindya" or "Mira Putri"
// for "Mira Anindya Putri"), or "". Profiles often shorten long names, so
// the full phrase alone misses them.
func partialName(haystack, name string) string {
	parts := strings.Fields(name)
	if len(parts) < 3 {
		return ""
	}
	for i := 0; i < len(parts); i++ {
		for j := i + 1; j < len(parts); j++ {
			if len([]rune(parts[i])) < 2 || len([]rune(parts[j])) < 2 {
				continue
			}
			if pair := parts[i] + " " + parts[j]; hasPhrase(haystack, pair) {
				return pair
			}
		}
	}
	return ""
}

// sharedSite reports whether a site is an institution's domain, such as a
// university, school or government site, that publishes pages about many
// people. Sharing such a site with a confirmed page says nothing about
// whose page it is.
func sharedSite(site string) bool {
	labels := strings.Split(site, ".")
	switch labels[len(labels)-1] {
	case "edu", "gov", "mil", "int":
		return true
	}
	if len(labels) >= 3 && len(labels[len(labels)-1]) == 2 {
		switch labels[len(labels)-2] {
		case "ac", "edu", "sch", "go", "gov", "mil", "or", "org":
			return true
		}
	}
	return false
}

// Titles and greetings that may stand next to a one-word name without being
// part of another person's full name.
var nameNeighbors = map[string]bool{
	"ibu": true, "bu": true, "pak": true, "bapak": true, "dr": true, "dra": true, "prof": true, "ms": true, "mrs": true,
	"miss": true, "mr": true, "by": true, "oleh": true, "bersama": true, "dengan": true, "and": true, "dan": true,
	"the": true, "profile": true, "profil": true, "about": true, "tentang": true, "kepada": true, "speaker": true,
	"dosen": true, "lecturer": true, "ketua": true, "kepala": true, "head": true, "kak": true, "mentor": true,
	"narasumber": true, "pembicara": true, "with": true, "from": true, "dari": true, "for": true, "untuk": true,
	"at": true, "di": true, "selamat": true, "meet": true, "dear": true, "hi": true, "halo": true,
}

// notNames are capitalized words that often follow a first name at the start
// of a sentence ("Haikal Saya ...", "Haikal Is ...") without being a surname.
var notNames = map[string]bool{
	"saya": true, "aku": true, "kami": true, "kita": true, "ini": true, "itu": true, "yang": true, "adalah": true,
	"merupakan": true, "juga": true, "sudah": true, "telah": true, "akan": true, "sedang": true, "is": true, "was": true,
	"has": true, "will": true, "here": true, "who": true, "university": true, "universitas": true, "college": true,
	"school": true, "sekolah": true, "linkedin": true, "instagram": true, "facebook": true, "github": true,
}

// mentionsOneWordName reports whether a one-word name appears on its own,
// as in "Mira, S.Kom." or "Ibu Mira", rather than inside another person's
// full name such as "Mira Putri" or "Siti Mira".
func mentionsOneWordName(values []string, name string) bool {
	nameLike := func(word string) bool {
		r := []rune(word)
		return len(r) > 1 && unicode.IsUpper(r[0]) && !nameNeighbors[strings.ToLower(word)] && !strings.EqualFold(word, name)
	}
	for _, value := range values {
		tokens := strings.FieldsFunc(value, func(r rune) bool { return unicode.IsSpace(r) })
		for i, token := range tokens {
			core := strings.TrimFunc(token, func(r rune) bool { return !unicode.IsLetter(r) })
			if !strings.EqualFold(core, name) {
				continue
			}
			// Punctuation such as "Mira," or "(Mira)" ends the name.
			startsClean := len(token) > 0 && unicode.IsLetter([]rune(token)[0])
			endsClean := len(token) > 0 && unicode.IsLetter([]rune(token)[len([]rune(token))-1])
			before, after := "", ""
			if i > 0 && startsClean {
				prev := tokens[i-1]
				if last := []rune(prev); len(last) > 0 && unicode.IsLetter(last[len(last)-1]) {
					before = prev
				}
			}
			if i+1 < len(tokens) && endsClean {
				next := tokens[i+1]
				if first := []rune(next); len(first) > 0 && unicode.IsLetter(first[0]) {
					after = strings.TrimFunc(next, func(r rune) bool { return !unicode.IsLetter(r) })
				}
			}
			before = strings.TrimFunc(before, func(r rune) bool { return !unicode.IsLetter(r) })
			if !nameLike(before) && !nameLike(after) {
				return true
			}
		}
	}
	return false
}

func pageKey(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	return strings.TrimSuffix(strings.TrimPrefix(raw, "www."), "/")
}

// letters keeps the letters of s, lowercased: "Haikal Satrio" and
// "haikal_satrio" both become "haikalsatrio".
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// handleHosts are sites whose first path part names the account, and the
// path parts that name a site section instead.
var handleHosts = map[string]bool{
	"instagram.com": true, "github.com": true, "x.com": true, "twitter.com": true, "tiktok.com": true,
	"youtube.com": true, "facebook.com": true, "pinterest.com": true, "huggingface.co": true, "medium.com": true,
	"threads.net": true, "threads.com": true, "dev.to": true, "gitlab.com": true, "bsky.app": true,
}
var siteSections = map[string]bool{
	"p": true, "reel": true, "reels": true, "stories": true, "explore": true, "groups": true, "events": true,
	"pages": true, "watch": true, "about": true, "search": true, "hashtag": true, "share": true, "login": true,
	"profile": true, "people": true, "photo": true, "photos": true, "status": true, "i": true, "home": true,
	"topics": true, "orgs": true, "features": true, "marketplace": true, "permalink.php": true, "story.php": true,
}

// pageHandle is the account a page belongs to, in letters only: the
// username a collector read, or the account named by the address, as in
// github.com/HaikalSatrio/NodeTrust or a LinkedIn post by
// linkedin.com/posts/haikal-satrio-49366b26b_....
func pageHandle(raw, username string) string {
	if h := letters(username); len(h) >= 3 {
		return h
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	for _, prefix := range []string{"web.", "m.", "id.", "en."} {
		host = strings.TrimPrefix(host, prefix)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	first := ""
	if len(parts) > 0 {
		first = strings.TrimPrefix(parts[0], "@")
	}
	switch {
	case strings.HasSuffix(host, "linkedin.com") && len(parts) >= 2 && parts[0] == "in":
		first = parts[1]
	case strings.HasSuffix(host, "linkedin.com") && len(parts) >= 2 && parts[0] == "posts":
		first, _, _ = strings.Cut(parts[1], "_")
	case strings.HasSuffix(host, "reddit.com") && len(parts) >= 2 && (parts[0] == "user" || parts[0] == "u"):
		first = parts[1]
	case !handleHosts[host] || siteSections[strings.ToLower(first)]:
		return ""
	}
	if h := letters(first); len(h) >= 3 {
		return h
	}
	return ""
}

// searchedPage is the page or username the search started from, when it
// started from one, in the form pageKey or pageHandle gives.
func searchedPage(c domain.Case) string {
	if c.Search == nil {
		return ""
	}
	for _, v := range []string{c.Search.URL, c.Search.Name, c.Target.Name} {
		if strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://") {
			return pageKey(v)
		}
	}
	return letters(c.Search.Username)
}

// confirmedIdentity collects the full names and usernames of the pages the
// subject marked as theirs. A name must have at least two words and differ
// from the searched name, so a first name alone never vouches for a page.
func confirmedIdentity(c domain.Case, raw map[string][]string, name string) ([]string, map[string]bool) {
	var names []string
	seen := map[string]bool{words(name): true}
	handles := map[string]bool{}
	add := func(full string) {
		full = strings.TrimSpace(full)
		key := words(full)
		if len(strings.Fields(key)) < 2 || len(strings.Fields(key)) > 4 || seen[key] || !profile.DisplayName(full) || pageTitle(strings.Fields(key)) {
			return
		}
		if name != "" && !strings.Contains(" "+key+" ", " "+strings.Fields(words(name))[0]+" ") {
			return
		}
		seen[key] = true
		names = append(names, full)
	}
	for _, p := range c.Candidates {
		if p.Decision != "CONFIRM" {
			continue
		}
		if h := pageHandle(p.ProfileURL, p.Username); len(h) >= 4 {
			handles[h] = true
		}
		if name == "" {
			continue
		}
		add(p.DisplayName)
		if full, ok := profile.NameFromTitle(p.ProfileURL, p.Label); ok {
			add(full)
		}
		if len(strings.Fields(name)) == 1 {
			add(longerName(raw[p.ID], name))
		}
	}
	// Longer names first, so "Haikal Satrio Dewandaru" is named before
	// "Haikal Satrio" when a page shows both.
	sort.SliceStable(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	return names, handles
}

// longerName returns the name a one-word name starts on a page, such as
// "Haikal Satrio" or "SHOLAHUDDIN MUHAMMAD ATHAR" for "Haikal" or
// "Sholahuddin", or "".
func longerName(values []string, name string) string {
	for _, value := range values {
		tokens := strings.Fields(value)
		for i, token := range tokens {
			core := strings.TrimFunc(token, func(r rune) bool { return !unicode.IsLetter(r) })
			if !strings.EqualFold(core, name) || !unicode.IsLetter([]rune(token)[len([]rune(token))-1]) {
				continue
			}
			out := []string{core}
			// A short value written all in lower case ("haikal andrean - Google
			// Scholar") names a person in lower case too, one word at most.
			lower := core == strings.ToLower(core) && len(tokens) <= 8
			for _, next := range tokens[i+1:] {
				word := strings.TrimFunc(next, func(r rune) bool { return !unicode.IsLetter(r) })
				r := []rune(word)
				if len(r) < 2 || nameNeighbors[strings.ToLower(word)] || notNames[strings.ToLower(word)] || len(out) == 4 {
					break
				}
				if !unicode.IsUpper(r[0]) && !(lower && len(out) == 1 && len(r) >= 3 && word == strings.ToLower(word)) {
					break
				}
				out = append(out, word)
				if word != next {
					break
				}
			}
			if len(out) > 1 {
				return strings.Join(out, " ")
			}
		}
	}
	return ""
}

// otherPerson returns a full name a page shows for the searched first name
// that matches none of the subject's own full names, or "". Names match when
// one holds every word of the other: "Haikal Satrio" and "Haikal Satrio
// Dewandaru" are one person, "Haikal Goffar" is another.
func otherPerson(p domain.Candidate, values []string, name string, own []string) string {
	first := strings.Fields(words(name))
	if len(first) == 0 {
		return ""
	}
	var names []string
	names = append(names, p.DisplayName)
	if full, ok := profile.NameFromTitle(p.ProfileURL, p.Label); ok {
		names = append(names, full)
	}
	names = append(names, longerName(values, strings.Fields(name)[0]))
	// A title often starts with the person's name: "Fariz Haikal - School
	// of Information Systems", "bayu haikal, BINUS University | Academia".
	if lead := titleLead.Split(strings.TrimSpace(p.Label), 2)[0]; lead != p.Label {
		names = append(names, lead)
	}
	for _, full := range names {
		key := strings.Fields(words(full))
		if len(key) < 2 || len(key) > 5 || !subsetWords(first[:1], key) || !profile.DisplayName(strings.TrimSpace(full)) {
			continue
		}
		if notNames[key[len(key)-1]] || nameNeighbors[key[0]] || pageTitle(key) {
			continue
		}
		same := false
		for _, o := range own {
			if subsetWords(key, strings.Fields(words(o))) || subsetWords(strings.Fields(words(o)), key) {
				same = true
				break
			}
		}
		if !same {
			return strings.TrimSpace(full)
		}
	}
	return ""
}

// pageTitle reports a "name" that is really a page or channel title, such
// as "Msbreewc Official Youtube Channel" or "Msbreewc Wiki".
func pageTitle(key []string) bool {
	for _, w := range key {
		switch w {
		case "official", "channel", "youtube", "tiktok", "instagram", "facebook", "wiki", "bio", "biography", "biodata",
			"profile", "profil", "page", "account", "fanpage", "fans", "store", "shop", "official's", "birthday", "star", "this":
			return true
		}
	}
	return false
}

var titleLead = regexp.MustCompile(`\s+[-–—|·]\s+|,\s+|\s*\|\s*`)

// subsetWords reports whether every word of a is in b. An initial stands
// for any word it starts: "Noya Dzakwan R." and "Noya Dzakwan Rahman".
func subsetWords(a, b []string) bool {
	for _, w := range a {
		found := false
		for _, x := range b {
			if w == x || len([]rune(w)) == 1 && strings.HasPrefix(x, w) || len([]rune(x)) == 1 && strings.HasPrefix(w, x) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
