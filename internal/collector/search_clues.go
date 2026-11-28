package collector

import (
	"regexp"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func validIdentityQuery(q Query) bool {
	if _, err := domain.NormalizeEmailClue(q.Email); err != nil {
		return false
	}
	if _, err := domain.NormalizeOrganizations(q.Organizations); err != nil {
		return false
	}
	return searchWords(q.Name+" "+q.Username+" "+q.Email) != ""
}

func emailClueMatches(email, text string) bool {
	if email == "" {
		return true
	}
	normalized, err := domain.NormalizeEmailClue(email)
	if err != nil {
		return false
	}
	for _, value := range emailTokens.FindAllString(text, -1) {
		if strings.EqualFold(strings.TrimRight(value, "."), normalized) {
			return true
		}
	}
	return false
}

var emailTokens = regexp.MustCompile(`[A-Za-z0-9._%+@-]+`)

func searchHintTerms(q Query) []string {
	terms := []string{q.Name, q.Username, q.Email, q.Company, q.Location}
	return append(terms, q.Organizations...)
}

func queryWithoutOptionalHints(q Query) Query {
	q.Company, q.Location, q.Organizations = "", "", nil
	return q
}

func relevantIndexedProfile(q Query, p Profile) bool {
	title, snippet := "", ""
	for _, fact := range p.Facts {
		if fact.Type == "search_title" {
			title += " " + fact.Value
		}
		if fact.Type == "search_snippet" {
			snippet += " " + fact.Value
		}
	}
	return relevantSearchResult(q, p.URL, title, snippet)
}
