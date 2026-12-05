package collector

import (
	"encoding/json"
	"net/url"
	"strings"
)

func focusedProfiles(profiles []Profile, q Query) []Profile {
	if !q.Focused {
		return profiles
	}
	allowed := map[string]bool{}
	for _, raw := range append([]string{q.URL}, q.URLs...) {
		if u, err := cleanURL(raw); err == nil && platformFor(u.Hostname()) == "web" {
			allowed[u.Hostname()] = true
		}
	}
	out := make([]Profile, len(profiles))
	copy(out, profiles)
	for i, p := range profiles {
		base, err := cleanURL(p.URL)
		if err != nil || !allowed[base.Hostname()] {
			continue
		}
		var links []researchLink
		for _, f := range p.Facts {
			if f.Type != "page_links" {
				continue
			}
			for _, raw := range strings.Fields(f.Value) {
				u, err := cleanURL(raw)
				if err != nil || u.Hostname() != base.Hostname() || u.RawQuery != "" || !relevantCrawlPath(u, q) {
					continue
				}
				links = append(links, researchLink{raw, "relevant page within a confirmed website; identity requires review"})
			}
		}
		if len(links) > 0 {
			raw, _ := json.Marshal(links)
			out[i].Facts = append(append([]Fact(nil), p.Facts...), Fact{Type: "profile_links", Value: string(raw)})
		}
	}
	return out
}

func relevantCrawlPath(u *url.URL, q Query) bool {
	path := strings.ToLower(u.Path)
	for _, blocked := range []string{"login", "logout", "signup", "register", "delete", "admin", "/search", "/tag/", "/category/"} {
		if strings.Contains(path, blocked) {
			return false
		}
	}
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '-' || r == '_' || r == '.' }) {
		switch part {
		case "about", "me", "bio", "biography", "cv", "resume", "education", "experience", "work", "projects", "portfolio", "publications", "research", "contact", "awards", "certifications", "skills", "blog", "articles", "posts", "talks", "achievements", "media":
			return true
		}
	}
	for _, name := range append([]string{q.Name}, q.Names...) {
		matches := 0
		for _, token := range strings.Fields(strings.ToLower(name)) {
			if len(token) > 2 && strings.Contains(path, token) {
				matches++
			}
		}
		if matches >= 2 {
			return true
		}
	}
	return false
}
