package collector

import "strings"

const maxSearchPhrases = 4

func sanitizeTerm(s string) string {
	return strings.TrimSpace(strings.NewReplacer(`"`, " ", "\r", " ", "\n", " ", "\\", " ").Replace(s))
}

func quoteTerm(s string) string { return `"` + s + `"` }

// MatchName returns the form of a name to look for in page text. A one-word
// name repeated to fill a first and last name field ("Nadia Nadia") becomes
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

// searchPhrases keeps the primary identity clue first. Optional hints only
// narrow later variants so a hint can never suppress the discovery query.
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
	site := ""
	if ValidSite(q.Site) {
		site = strings.ToLower(q.Site)
	}
	if q.Focused && (company != "" || site != "" || len(q.Organizations) > 0) {
		// The chosen person's context comes first; the bare name was already
		// searched and mostly returns people with the same name.
		if primary == name && q.Email == "" {
			// "Nadia Nadia" is how a one-word name is often recorded; pages
			// about the person usually just say "Nadia".
			base = quoteTerm(MatchName(name))
		}
		phrases := []string{}
		if company != "" {
			phrases = append(phrases, base+" "+quoteTerm(company))
		}
		if site != "" {
			phrases = append(phrases, base+" site:"+site)
		}
		for _, organization := range q.Organizations {
			phrases = append(phrases, base+" "+quoteTerm(sanitizeTerm(organization)))
		}
		if location != "" {
			phrases = append(phrases, base+" "+quoteTerm(location))
		}
		if len(phrases) > maxSearchPhrases {
			phrases = phrases[:maxSearchPhrases]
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
