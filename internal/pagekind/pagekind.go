// Package pagekind tells a profile, which represents a person, from a post,
// photo, video or document, which only mentions them.
package pagekind

import (
	"net/url"
	"strings"
)

// WebPage is the kind of a URL that is neither a known profile nor known
// content, such as a personal site or a news article.
const WebPage = "Web page"

var instagramReserved = map[string]bool{
	"about": true, "accounts": true, "developer": true, "directory": true,
	"explore": true, "legal": true, "p": true, "reel": true, "reels": true,
	"stories": true, "tv": true,
}

// Classify names what a confirmed URL actually is. A profile represents the
// person; a post, video or document is a public source where the person or
// their details appeared. The distinction matters because a group post is not
// a second account and does not prove that the subject posted it.
func Classify(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return WebPage, false
	}
	hostname := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	segments := []string{}
	for _, part := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if part != "" {
			segments = append(segments, part)
		}
	}
	first := ""
	if len(segments) > 0 {
		first = strings.ToLower(segments[0])
	}
	contains := func(want string) bool {
		for _, part := range segments {
			if strings.EqualFold(part, want) {
				return true
			}
		}
		return false
	}
	switch {
	case hostname == "instagram.com" || strings.HasSuffix(hostname, ".instagram.com"):
		if len(segments) == 1 && !instagramReserved[first] {
			return "Instagram profile", true
		}
		return "Instagram post", false
	case hostname == "facebook.com" || strings.HasSuffix(hostname, ".facebook.com"):
		switch {
		case first == "groups" && (contains("posts") || contains("permalink")):
			return "Facebook group post", false
		case first == "groups":
			return "Facebook group", false
		case first == "photo.php" || contains("photos"):
			return "Facebook photo", false
		case first == "watch" || first == "reel" || first == "videos":
			return "Facebook video", false
		case first == "events":
			return "Facebook event", false
		case first == "marketplace":
			return "Facebook marketplace post", false
		case first == "story.php" || first == "permalink.php":
			return "Facebook post", false
		case first == "profile.php" || first == "people" || len(segments) == 1:
			return "Facebook profile", true
		default:
			return "Facebook page or post", false
		}
	case hostname == "linkedin.com" || strings.HasSuffix(hostname, ".linkedin.com"):
		switch {
		case first == "in":
			return "LinkedIn profile", true
		case first == "company" || first == "school":
			return "LinkedIn page", false
		case first == "posts" || first == "pulse":
			return "LinkedIn post", false
		default:
			return "LinkedIn page", false
		}
	case hostname == "youtu.be":
		return "YouTube video", false
	case hostname == "youtube.com" || strings.HasSuffix(hostname, ".youtube.com"):
		switch first {
		case "watch", "shorts", "embed", "live":
			return "YouTube video", false
		case "channel", "c", "user":
			return "YouTube channel", true
		default:
			if strings.HasPrefix(first, "@") {
				return "YouTube channel", true
			}
			return "YouTube page", false
		}
	case hostname == "anyflip.com" || strings.HasSuffix(hostname, ".anyflip.com"),
		hostname == "slideshare.net" || strings.HasSuffix(hostname, ".slideshare.net"),
		hostname == "scribd.com" || strings.HasSuffix(hostname, ".scribd.com"):
		return "Document", false
	case hostname == "docs.google.com" && first == "document":
		return "Document", false
	case hostname == "tiktok.com" || strings.HasSuffix(hostname, ".tiktok.com"):
		if contains("video") {
			return "TikTok video", false
		}
		if strings.HasPrefix(first, "@") {
			return "TikTok profile", true
		}
		return "TikTok page", false
	case hostname == "x.com" || hostname == "twitter.com" || strings.HasSuffix(hostname, ".twitter.com"):
		if contains("status") {
			return "X post", false
		}
		return "X profile", len(segments) == 1
	case hostname == "github.com" || strings.HasSuffix(hostname, ".github.com"):
		if len(segments) == 1 {
			return "GitHub profile", true
		}
		return "GitHub page", false
	}
	switch Outlet(raw) {
	case Encyclopedia:
		return "Encyclopedia article", false
	case Press:
		return "News article", false
	}
	return WebPage, false
}

// Profile reports whether a URL is a profile rather than content on a page.
func Profile(raw string) bool {
	_, profile := Classify(raw)
	return profile
}

// Outlet kinds: pages that publish about a person to everyone. A detail they
// carry is common knowledge, and none of them is the person's own profile,
// even when its title starts with the person's name.
const (
	Encyclopedia = "encyclopedia"
	Press        = "press"
)

var outlets = map[string]string{
	"wikipedia.org": Encyclopedia, "wikiwand.com": Encyclopedia, "wikidata.org": Encyclopedia,
	"britannica.com": Encyclopedia, "imdb.com": Encyclopedia, "famousbirthdays.com": Encyclopedia,
	"fandom.com": Encyclopedia,

	"kompas.com": Press, "detik.com": Press, "tribunnews.com": Press, "liputan6.com": Press,
	"kumparan.com": Press, "cnnindonesia.com": Press, "cnbcindonesia.com": Press, "tempo.co": Press,
	"okezone.com": Press, "sindonews.com": Press, "suara.com": Press, "idntimes.com": Press,
	"merdeka.com": Press, "viva.co.id": Press, "antaranews.com": Press, "republika.co.id": Press,
	"jawapos.com": Press, "kapanlagi.com": Press, "insertlive.com": Press, "grid.id": Press,
	"bisnis.com": Press, "kontan.co.id": Press, "kompasiana.com": Press, "orami.co.id": Press, "beritasatu.com": Press, "thejakartapost.com": Press,
	"bbc.com": Press, "bbc.co.uk": Press, "cnn.com": Press, "reuters.com": Press, "apnews.com": Press,
	"nytimes.com": Press, "theguardian.com": Press, "forbes.com": Press, "bloomberg.com": Press,
	"washingtonpost.com": Press, "wsj.com": Press, "people.com": Press, "variety.com": Press,
	"billboard.com": Press, "tmz.com": Press, "techcrunch.com": Press, "businessinsider.com": Press,
	"ft.com": Press, "scmp.com": Press, "straitstimes.com": Press, "channelnewsasia.com": Press,
}

// Outlet reports whether a URL is an encyclopedia or news page, and which.
func Outlet(raw string) string {
	kind, _ := OutletHost(raw)
	return kind
}

// OutletHost is Outlet with the outlet's domain, so that two articles on one
// site count as one place that published a detail.
func OutletHost(raw string) (string, string) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	for host != "" {
		if kind, ok := outlets[host]; ok {
			return kind, host
		}
		i := strings.IndexByte(host, '.')
		if i < 0 {
			break
		}
		host = host[i+1:]
	}
	return "", ""
}
