package collector

import "strings"

// companySeed is a public, well-known affiliation: its likely institution
// domains and the fuller spellings of an abbreviated clue. This is only a
// search hint. A page that repeats one of these words is still unverified
// evidence, and an operator-supplied site always outranks a seed domain.
type companySeed struct {
	Domains []string
	Aliases []string
}

// companySeeds is deliberately small and explicit. It covers abbreviations
// that a page spells out in full (so "Binus" matches "Bina Nusantara
// University"), and the domains those institutions publish people on. Add an
// entry only when the spelling and domain are stable and public.
var companySeeds = map[string]companySeed{
	"binus":            {Domains: []string{"binus.ac.id", "binus.edu"}, Aliases: []string{"bina nusantara", "binus university"}},
	"bina nusantara":   {Domains: []string{"binus.ac.id", "binus.edu"}, Aliases: []string{"binus", "binus university"}},
	"binus university": {Domains: []string{"binus.ac.id", "binus.edu"}, Aliases: []string{"binus", "bina nusantara"}},
	"ugm":              {Domains: []string{"ugm.ac.id"}, Aliases: []string{"universitas gadjah mada", "gadjah mada university"}},
	"itb":              {Domains: []string{"itb.ac.id"}, Aliases: []string{"institut teknologi bandung", "bandung institute of technology"}},
	"ipb":              {Domains: []string{"ipb.ac.id"}, Aliases: []string{"institut pertanian bogor", "ipb university"}},
	"its":              {Domains: []string{"its.ac.id"}, Aliases: []string{"institut teknologi sepuluh nopember"}},
	"unpad":            {Domains: []string{"unpad.ac.id"}, Aliases: []string{"universitas padjadjaran"}},
	"undip":            {Domains: []string{"undip.ac.id"}, Aliases: []string{"universitas diponegoro"}},
	"ui":               {Domains: []string{"ui.ac.id"}, Aliases: []string{"universitas indonesia"}},
}

// words shared by many institutions and roles. They do not identify an
// affiliation on their own, so a company clue matches on its full phrase or on
// a distinctive word.
var genericAffiliationWords = map[string]bool{
	"university": true, "universitas": true, "institute": true, "institut": true, "school": true, "sekolah": true,
	"college": true, "program": true, "programme": true, "department": true, "faculty": true, "fakultas": true,
	"jurusan": true, "prodi": true, "studi": true, "study": true, "studies": true, "lab": true, "laboratory": true,
	"center": true, "centre": true, "the": true, "of": true, "and": true, "dan": true, "for": true, "inc": true,
	"ltd": true, "tbk": true, "company": true, "group": true, "indonesia": true, "head": true, "deputy": true,
	"science": true, "sciences": true, "computer": true, "technology": true, "teknologi": true, "informatika": true,
}

// companySiteDomains returns the domains to search with a "site:" phrase for
// a query's company clue. An operator-supplied site outranks every seed
// domain, so the seed is only consulted when the operator gave no site. It is
// a search hint; a result still needs review to count as the subject's page.
func companySiteDomains(q Query, limit int) []string {
	if limit < 1 {
		return nil
	}
	if ValidSite(q.Site) {
		return []string{strings.ToLower(q.Site)}
	}
	return CompanySites(q.Company, limit)
}

func seedFor(company string) (companySeed, bool) {
	hay := " " + searchWords(company) + " "
	for key, seed := range companySeeds {
		if strings.Contains(hay, " "+key+" ") {
			return seed, true
		}
	}
	return companySeed{}, false
}

// CompanySites returns up to `limit` public institution domains for a company
// clue. An operator-supplied site should be tried first by the caller.
func CompanySites(company string, limit int) []string {
	if strings.TrimSpace(company) == "" || limit < 1 {
		return nil
	}
	seed, ok := seedFor(company)
	if !ok {
		return nil
	}
	out := []string{}
	for _, domain := range seed.Domains {
		if ValidSite(domain) && len(out) < limit {
			out = append(out, domain)
		}
	}
	return out
}

// CompanyAliases returns fuller public spellings for an abbreviated company
// clue, such as "Bina Nusantara" for "Binus".
func CompanyAliases(company string) []string {
	seed, ok := seedFor(company)
	if !ok {
		return nil
	}
	return append([]string(nil), seed.Aliases...)
}

// AffiliationMention reports whether a page repeats an affiliation clue. It
// matches the full phrase or one of its distinctive words, and it also accepts
// a known fuller spelling of an abbreviation. Matching text is a review clue,
// never proof of employment.
func AffiliationMention(clue, text string) bool {
	spellings := append([]string{clue}, CompanyAliases(clue)...)
	haystack := " " + searchWords(text) + " "
	for _, spelling := range spellings {
		phrase := searchWords(spelling)
		if phrase == "" {
			continue
		}
		if strings.Contains(haystack, " "+phrase+" ") {
			return true
		}
		for _, word := range strings.Fields(phrase) {
			if len([]rune(word)) >= 4 && !genericAffiliationWords[word] && strings.Contains(haystack, " "+word+" ") {
				return true
			}
		}
	}
	return false
}

// ExpandsName reports whether a fuller public name starts with the supplied
// short name, such as "Haikal Satrio Dewandaru" for "Haikal". It is a review
// clue that the public name extends the operator's keyword, not proof that the
// person is the same.
func ExpandsName(short, full string) bool {
	want, got := strings.Fields(searchWords(short)), strings.Fields(searchWords(full))
	if len(want) != 1 || len(got) < 2 || len(got) > 6 {
		return false
	}
	return want[0] == got[0] && plausiblePersonName(full)
}

// AffiliationMatches reports whether a stated public affiliation matches the
// operator's company clue: an exact normalized phrase, a known fuller
// spelling, or a shared distinctive word. A mismatch is reported as review
// context, never as a failed identity.
func AffiliationMatches(want, got string) bool {
	if strings.TrimSpace(want) == "" || strings.TrimSpace(got) == "" {
		return false
	}
	if strings.EqualFold(strings.Join(strings.Fields(want), " "), strings.Join(strings.Fields(got), " ")) {
		return true
	}
	return AffiliationMention(want, got) || AffiliationMention(got, want)
}
