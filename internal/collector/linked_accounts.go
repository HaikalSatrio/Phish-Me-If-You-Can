package collector

import (
	"net/url"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"golang.org/x/net/html"
)

// AccountRoute reports the platform and lowercased handle of a public profile
// URL, using the same route rules as linked-account discovery.
func AccountRoute(raw string) (platform, handle string, ok bool) {
	clue, _, ok := publicAccountRoute(raw)
	return clue.Platform, clue.Username, ok
}

func publicAccountRoute(raw string) (domain.AccountClue, string, bool) {
	u, err := cleanURL(raw)
	if err != nil || u.Scheme != "https" || u.Port() != "" && u.Port() != "443" {
		return domain.AccountClue{}, "", false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return domain.AccountClue{}, "", false
	}
	for key := range query {
		if strings.HasPrefix(strings.ToLower(key), "utm_") || key == "igsh" || key == "igshid" || key == "hl" || key == "fbclid" {
			query.Del(key)
		}
	}
	if len(query) > 0 {
		return domain.AccountClue{}, "", false
	}
	platform := platformFor(u.Hostname())
	host := strings.ToLower(u.Hostname())
	profileHost := false
	for _, known := range Platforms() {
		if known.Name != platform {
			continue
		}
		for _, domain := range known.Domains {
			profileHost = profileHost || host == domain || host == "www."+domain
		}
	}
	if platform == "linkedin" {
		prefix := strings.TrimSuffix(host, ".linkedin.com")
		profileHost = profileHost || strings.HasSuffix(host, ".linkedin.com") && len(prefix) == 2 && validSearchToken(prefix, "")
	}
	if !profileHost {
		return domain.AccountClue{}, "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	handle := ""
	switch platform {
	case "instagram", "github", "devto", "facebook", "x", "pinterest":
		if len(parts) == 1 {
			handle = parts[0]
		}
	case "linkedin":
		if len(parts) == 2 && parts[0] == "in" {
			handle = parts[1]
		}
	case "reddit":
		if len(parts) == 2 && parts[0] == "user" {
			handle = parts[1]
		}
	case "bluesky":
		if len(parts) == 2 && parts[0] == "profile" {
			handle = parts[1]
		}
	case "tiktok", "youtube", "threads":
		if len(parts) == 1 && strings.HasPrefix(parts[0], "@") {
			handle = strings.TrimPrefix(parts[0], "@")
		}
	}
	if handle == "" {
		return domain.AccountClue{}, "", false
	}
	reserved := " accounts account login logout signin signup sign_in sign_up home explore settings privacy policy policies terms help support share intent search directory public about contact features pricing topics trending collections notifications messages p reel reels stories watch channel feed tagged developer developers organizations orgs marketplace sessions "
	if strings.Contains(reserved, " "+strings.ToLower(handle)+" ") {
		return domain.AccountClue{}, "", false
	}
	clue := domain.AccountClue{Platform: platform, Username: strings.ToLower(handle)}
	canonical, err := accountURL(clue.Platform, clue.Username)
	return clue, canonical, err == nil
}

func explicitPublicAccountLink(n *html.Node, base *url.URL) (string, bool) {
	ref, err := url.Parse(attr(n, "href"))
	if err != nil || attr(n, "href") == "" || strings.HasPrefix(attr(n, "href"), "#") {
		return "", false
	}
	clue, target, ok := publicAccountRoute(base.ResolveReference(ref).String())
	if !ok {
		return "", false
	}
	source, _, sourceIsAccount := publicAccountRoute(base.String())
	if sourceIsAccount && source == clue {
		return "", false
	}
	profileDetails := false
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if ignoredProfileNode(parent) || parent.Type == html.ElementNode && (parent.Data == "nav" || parent.Data == "aside") {
			return "", false
		}
		if attr(parent, "itemprop") == "worksFor" || attr(parent, "itemprop") == "homeLocation" {
			return "", false
		}
		profileDetails = profileDetails || hasClass(parent, "vcard-details")
	}
	for _, rel := range strings.Fields(strings.ToLower(attr(n, "rel"))) {
		if rel == "me" {
			return target, true
		}
	}
	label := strings.ToLower(strings.Join(strings.Fields(profileFieldText(n)), " "))
	for _, personal := range []string{"my instagram", "my linkedin", "my github", "my bluesky", "my tiktok", "my youtube", "my twitter", "my x", "my facebook", "my threads", "second account", "secondary account", "akun kedua", "akun cadangan", "instagram pribadi", "akun instagram saya"} {
		if label == personal {
			return target, true
		}
	}
	return target, sourceIsAccount && profileDetails && (label == clue.Platform || clue.Platform == "x" && label == "twitter")
}
