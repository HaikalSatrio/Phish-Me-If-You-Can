package collector

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/personname"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
)

func directoryResult(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return true
	}
	path := strings.ToLower(u.Path)
	switch platformFor(u.Hostname()) {
	case "linkedin":
		return strings.HasPrefix(path, "/pub/dir/") || strings.HasPrefix(path, "/directory/") || strings.HasPrefix(path, "/search/")
	case "facebook":
		return strings.HasPrefix(path, "/public/") || strings.HasPrefix(path, "/search/")
	}
	return false
}

// Partial names admit review candidates only when an individual profile title
// contains an ordered subset of the supplied name, with at least two words.
func partialProfileName(q Query, raw, title string) bool {
	if q.Username != "" {
		return false
	}
	name, ok := profile.NameFromTitle(raw, title)
	if !ok {
		return false
	}
	want, got := strings.Fields(searchWords(q.Name)), strings.Fields(searchWords(name))
	if len(got) < 2 || len(got) >= len(want) {
		return false
	}
	at := 0
	for _, word := range want {
		if at < len(got) && word == got[at] {
			at++
		}
	}
	return at == len(got)
}

func relevantSearchResult(q Query, raw, title, snippet string) bool {
	if shortContextName(q) && genericNameResult(q.Name, raw, title) {
		return false
	}
	if !emailClueMatches(q.Email, title+" "+snippet) {
		return false
	}
	// A single common given name must arrive with the affiliation the operator
	// supplied; otherwise every namesake passes and crowds out the subject.
	// The exceptions are an individual profile title that expands the name to
	// a fuller one, and a page published on the affiliation's own domain.
	if shortContextName(q) && !affiliationClaimed(q, title+" "+snippet, raw) && !expandsShortName(q, raw, title) {
		return false
	}
	if conflictingLeadingName(q, raw, title, snippet) {
		return false
	}
	// A platform-scoped handle query seeks that account, not another user's mention.
	// Unscoped research queries still retain public third-party references.
	if q.Username != "" && q.Platform != "" && q.Platform != "all" && q.Platform != "web" {
		expected, err := accountURL(q.Platform, q.Username)
		actual, parseErr := cleanURL(raw)
		if err == nil && parseErr == nil {
			account, _ := url.Parse(expected)
			path, prefix := strings.ToLower(strings.TrimSuffix(actual.Path, "/")), strings.ToLower(strings.TrimSuffix(account.Path, "/"))
			if platformFor(actual.Hostname()) != q.Platform || path != prefix && !strings.HasPrefix(path, prefix+"/") {
				return false
			}
		}
	}
	return !directoryResult(raw) && (relevantResult(q, title+" "+snippet+" "+raw) || partialProfileName(q, raw, title))
}

// affiliationClaimed reports whether page text or its URL repeats the
// affiliation the operator supplied for a short name. It checks the company
// clue (including known fuller spellings), the related organizations, an
// operator-supplied site, and the seed domains of a company. A match is a
// review clue that the page may be about the subject, never proof of identity.
func affiliationClaimed(q Query, text, raw string) bool {
	clues := append([]string{q.Company}, q.Organizations...)
	for _, clue := range clues {
		if strings.TrimSpace(clue) != "" && AffiliationMention(clue, text) {
			return true
		}
	}
	sites := []string{}
	if ValidSite(q.Site) {
		sites = append(sites, strings.ToLower(q.Site))
	}
	sites = append(sites, CompanySites(q.Company, 2)...)
	host := ""
	if u, err := url.Parse(raw); err == nil {
		host = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	}
	for _, site := range sites {
		if host != "" && (host == site || strings.HasSuffix(host, "."+site)) {
			return true
		}
	}
	return false
}

// expandsShortName reports whether an individual profile title states a fuller
// name that starts with the short query name, such as "Haikal Satrio Dewandaru
// - Data Analyst" for the query "Haikal". Only a profile title counts: a page
// that merely mentions a fuller name is not the subject's own profile.
func expandsShortName(q Query, raw, title string) bool {
	name, ok := profile.NameFromTitle(raw, title)
	if !ok {
		return false
	}
	want, got := strings.Fields(searchWords(q.Name)), strings.Fields(searchWords(name))
	if len(want) != 1 || len(got) < 2 {
		return false
	}
	return want[0] == got[0]
}

func genericNameResult(name, raw, title string) bool {
	if _, individual := profile.NameFromTitle(raw, title); individual {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	t := " " + searchWords(title) + " "
	for _, phrase := range []string{"name meaning", "meaning of the name", "baby names", "origin and meaning"} {
		if strings.Contains(t, " "+phrase+" ") {
			return true
		}
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "behindthename.com" || host == "nameberry.com" || host == "en.wiktionary.org" {
		return true
	}
	if host == "en.wikipedia.org" {
		topic := strings.TrimPrefix(strings.ToLower(u.Path), "/wiki/")
		want := strings.ReplaceAll(searchWords(name), " ", "_")
		return topic == want || strings.HasPrefix(topic, want+"_(")
	}
	return false
}

func conflictingLeadingName(q Query, raw, title, snippet string) bool {
	if q.Username != "" || len(strings.Fields(q.Name)) < 2 {
		return false
	}
	name, ok := profile.NameFromTitle(raw, title)
	if !ok {
		u, err := url.Parse(raw)
		if err == nil && strings.HasSuffix(strings.ToLower(u.Hostname()), ".wikipedia.org") && strings.HasPrefix(u.Path, "/wiki/") && strings.HasSuffix(title, " - Wikipedia") {
			name = strings.TrimSuffix(title, " - Wikipedia")
			ok = plausiblePersonName(name)
		}
	}
	if !ok {
		return false
	}
	want, got := searchWords(q.Name), searchWords(name)
	if before, _, found := strings.Cut(got, want); found {
		honorificsOnly := strings.TrimSpace(before) != ""
		for _, word := range strings.Fields(before) {
			switch word {
			case "dr", "prof", "mr", "mrs", "ms", "bapak", "ibu":
			default:
				honorificsOnly = false
			}
		}
		if honorificsOnly {
			return false
		}
	}
	for _, claim := range personname.Find(q.Name, snippet) {
		if personname.Equal(claim.Name, name) || personname.Equal(claim.Alias, name) {
			return false
		}
	}
	alias := `(?im)(?:^|[.!?\n][ \t]*)` + regexp.QuoteMeta(strings.TrimSpace(name)) + `,?[ \t]+(?:is[ \t]+)?(?:also known as|known as|dikenal sebagai)[ \t]+` + regexp.QuoteMeta(strings.TrimSpace(q.Name)) + `(?:[.!,;]|$)`
	if regexp.MustCompile(alias).MatchString(snippet) {
		return false
	}
	return strings.Contains(" "+got+" ", " "+want+" ") && !strings.HasPrefix(got, want+" ") && got != want
}

// AcceptIndexedPerson exposes the same candidate filter used by public search
// collectors for replaying labeled index results without network requests.
func AcceptIndexedPerson(q Query, raw, title, snippet string) bool {
	return relevantSearchResult(q, raw, title, snippet)
}

func indexedProfile(q Query, raw, source, title, snippet string) Profile {
	u, _ := url.Parse(raw)
	p := Profile{Key: keyFor("web", raw), Platform: platformFor(u.Hostname()), URL: raw, SourceURL: source, Facts: []Fact{{"search_title", title}, {"search_snippet", snippet}, {"indexed_url", raw}}}
	if partialProfileName(q, raw, title) {
		p.DiscoveryBasis = "partial observed profile name; missing name components require operator identity review"
	}
	return p
}
