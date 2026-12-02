package collector

import (
	"regexp"
	"strings"
)

var siteDomain = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*\.[a-z]{2,24}$`)

// ValidSite reports whether s is a bare domain usable in a "site:" phrase.
func ValidSite(s string) bool {
	return len(s) <= 253 && siteDomain.MatchString(strings.ToLower(s))
}

// SiteScope returns the registrable domain of a public page on an
// institution or personal site, such as example.ac.id for
// https://cs.example.ac.id/people/x/. Social platforms and large shared hosts
// return "", since a site search there does not narrow results to one person.
func SiteScope(raw string) string {
	u, err := cleanURL(raw)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if platformFor(host) != "web" {
		return ""
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return ""
	}
	keep := 2
	second := labels[len(labels)-2]
	if len(labels) >= 3 && len(labels[len(labels)-1]) == 2 {
		switch second {
		case "ac", "co", "or", "go", "sch", "net", "web", "my", "mil", "com", "edu", "gov", "org", "biz":
			keep = 3
		}
	}
	domain := strings.Join(labels[len(labels)-keep:], ".")
	switch domain {
	case "google.com", "wikipedia.org", "researchgate.net", "academia.edu", "medium.com", "blogspot.com", "wordpress.com",
		"scribd.com", "slideshare.net", "ieee.org", "springer.com", "sciencedirect.com", "kompasiana.com", "garuda.kemdiktisaintek.go.id":
		return ""
	}
	if !ValidSite(domain) {
		return ""
	}
	return domain
}
