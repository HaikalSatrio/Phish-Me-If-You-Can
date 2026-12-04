package domain

import (
	"strings"
	"unicode"
)

// FactReview is the subject's own answer about one public detail: MINE, it
// is theirs; NOT_MINE, it belongs to someone else; PENDING, take the earlier
// answer back. The answer applies to the value wherever it appears, because a
// number that is not the subject's is not theirs on any page.
type FactReview struct {
	Category string `json:"category"`
	Value    string `json:"value"`
	Decision string `json:"decision"`
	At       string `json:"at"`
	Reason   string `json:"reason"`
}

// FactKey identifies a value within its category. Phone numbers reduce to
// their digits, with a +62 country code written as a leading 0, so one number
// written two ways shares an answer; other values ignore case and spacing.
func FactKey(category, value string) string {
	v := strings.Join(strings.Fields(strings.ToLower(value)), " ")
	if category == "phone" || category == "messaging_account" {
		d := strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) {
				return r
			}
			return -1
		}, value)
		if strings.HasPrefix(d, "62") {
			d = "0" + d[2:]
		}
		if d != "" {
			v = d
		}
	}
	return category + "|" + v
}

// FactDecisions gives the latest answer for each fact key. PENDING removes an
// earlier answer, so the key is left out.
func FactDecisions(c Case) map[string]string {
	out := map[string]string{}
	for _, r := range c.FactReviews {
		key := FactKey(r.Category, r.Value)
		if r.Decision == "PENDING" {
			delete(out, key)
			continue
		}
		out[key] = r.Decision
	}
	return out
}
