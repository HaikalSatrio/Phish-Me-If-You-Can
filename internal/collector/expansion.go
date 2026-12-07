package collector

import "strings"

const maxSearchPhrases = 4

// maxTopicPhrases bounds the extra phrases built from details the subject's
// own posts revealed, so a long post history cannot turn one Deep Search
// into dozens of queries.
const maxTopicPhrases = 6

func shortContextName(q Query) bool {
	return q.Username == "" && q.Email == "" && len(strings.Fields(MatchName(q.Name))) == 1 && (strings.TrimSpace(q.Company) != "" || len(q.Organizations) > 0 || ValidSite(q.Site))
}

func sanitizeTerm(s string) string {
	return strings.TrimSpace(strings.NewReplacer(`"`, " ", "\r", " ", "\n", " ", "\\", " ").Replace(s))
}

func quoteTerm(s string) string { return `"` + s + `"` }

// MatchName returns the form of a name to look for in page text. A one-word
// name repeated to fill a first and last name field ("Mira Mira") becomes
// the single word; other names are returned unchanged.
func MatchName(name string) string {
	parts := strings.Fields(name)
	if len(parts) < 2 {
		return strings.TrimSpace(name)
	}
	for _, part := range parts[1:] {
		if !strings.EqualFold(part, parts[0]) {
			return strings.Join(parts, " ")
		}
	}
	return parts[0]
}

func searchPhrases(q Query) []string {
	name := sanitizeTerm(q.Name)
	username := strings.TrimPrefix(sanitizeTerm(q.Username), "@")
	primary := name
	if username != "" {
		primary = username
	}
	if primary == "" {
		primary = sanitizeTerm(q.Email)
	}
	if primary == "" {
		return nil
	}
	base := quoteTerm(primary)
	if q.Email != "" && !strings.EqualFold(primary, q.Email) {
		base += " " + quoteTerm(sanitizeTerm(q.Email))
	}
	if q.Purpose == "biography" {
		return []string{base + " biography real name"}
	}
	company := sanitizeTerm(q.Company)
	location := sanitizeTerm(q.Location)
	role := sanitizeTerm(q.Role)
	site := ""
	if ValidSite(q.Site) {
		site = strings.ToLower(q.Site)
	}
	contextFirst := shortContextName(q)
	if (q.Focused || contextFirst) && (company != "" || site != "" || len(q.Organizations) > 0 || location != "" || len(q.Topics) > 0 || role != "") {
		if primary == name && q.Email == "" {
			// "Mira Mira" is how a one-word name is often recorded; pages
			// about the person usually just say "Mira".
			base = quoteTerm(MatchName(name))
		}
		phrases := []string{}
		// A follow-up search for what the subject's posts revealed has
		// already searched the bare name. When the collection knows both the
		// company and the role, run the full name alone too: a name-only
		// query reaches pages that a name-plus-employer query misses.
		fullNameOnly := q.Focused && username == "" && q.Email == "" && len(q.Topics) == 0 &&
			(len(strings.Fields(MatchName(name))) >= 3 || (company != "" && role != ""))
		if fullNameOnly {
			phrases = append(phrases, base)
		}
		if company != "" {
			if role != "" {
				// The role a page states often differs from its employer
				// wording, so search the two clues together as well as apart.
				phrases = append(phrases, base+" "+quoteTerm(company)+" "+quoteTerm(role))
			}
			phrases = append(phrases, base+" "+quoteTerm(company))
			// An abbreviated company clue ("Binus") misses pages that spell
			// the affiliation out in full ("Bina Nusantara"), and pages
			// published on the institution's own domain are the most likely
			// place to find its people. Both are search hints only. An
			// operator-supplied site outranks the seed domain.
			for _, domain := range companySiteDomains(q, 1) {
				phrases = append(phrases, base+" site:"+domain)
			}
			for _, alias := range CompanyAliases(q.Company) {
				if alias = sanitizeTerm(alias); alias != "" {
					phrases = append(phrases, base+" "+quoteTerm(alias))
					break
				}
			}
		} else if role != "" {
			phrases = append(phrases, base+" "+quoteTerm(role))
		}
		if company == "" && site != "" {
			phrases = append(phrases, base+" site:"+site)
		}
		for _, organization := range q.Organizations {
			phrases = append(phrases, base+" "+quoteTerm(sanitizeTerm(organization)))
		}
		if location != "" {
			phrases = append(phrases, base+" "+quoteTerm(location))
		}
		limit := maxSearchPhrases
		topics := 0
		for _, topic := range q.Topics {
			topic = sanitizeTerm(topic)
			if topic == "" || topics == maxTopicPhrases {
				continue
			}
			topics++
			phrases = append(phrases, base+" "+quoteTerm(topic))
		}
		limit += topics
		if contextFirst && !q.Focused {
			if len(phrases) >= maxSearchPhrases {
				phrases = phrases[:maxSearchPhrases-1]
			}
			// A one-word name is often a common given name, so a bare fallback
			// ("Mira") returns namesakes and name-definition pages. Keep the
			// affiliation as the fallback instead: the same context words
			// without exact quotes, which reaches pages that miss the quoted
			// phrase without dropping the company, site, or organization.
			if fallback := unquotePhrase(phrases[0]); fallback != "" {
				phrases = append(phrases, fallback)
			}
		}
		if len(phrases) > limit {
			phrases = phrases[:limit]
		}
		return phrases
	}
	phrases := []string{base}
	for _, organization := range q.Organizations {
		phrases = append(phrases, base+" "+quoteTerm(sanitizeTerm(organization)))
	}
	if q.Email == "" && username == "" && len(strings.Fields(name)) >= 3 && (q.Platform == "" || q.Platform == "linkedin") {
		suffix := ""
		if q.Platform == "" {
			suffix = " (site:linkedin.com)"
			phrases = append(phrases, base+suffix)
		}
		phrases = append(phrases, quoteTerm(strings.Join(strings.Fields(name)[:2], " "))+suffix)
	}
	if name != "" && username != "" && !strings.EqualFold(name, username) {
		phrases = append(phrases, base+" "+quoteTerm(name))
	}
	if company != "" {
		phrases = append(phrases, base+" "+quoteTerm(company))
	}
	if location != "" {
		phrases = append(phrases, base+" "+quoteTerm(location))
	}
	if company != "" && location != "" {
		phrases = append(phrases, base+" "+quoteTerm(company)+" "+quoteTerm(location))
	}
	seen := map[string]bool{}
	out := make([]string, 0, maxSearchPhrases)
	for _, phrase := range phrases {
		if seen[phrase] {
			continue
		}
		seen[phrase] = true
		out = append(out, phrase)
		if len(out) == maxSearchPhrases {
			break
		}
	}
	return out
}
