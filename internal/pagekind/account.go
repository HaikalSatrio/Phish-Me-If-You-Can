package pagekind

import (
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Account reports whether a URL is a person's own account: every profile
// Classify knows, plus the social profile shapes it leaves as web pages
// (Bluesky, Threads, Reddit, Telegram). Classify is not widened instead,
// because clue extraction relies on its current answers.
func Account(raw string) bool {
	if Profile(raw) {
		return true
	}
	host, segments := parts(raw)
	switch {
	case host == "bsky.app":
		return len(segments) == 2 && strings.EqualFold(segments[0], "profile")
	case host == "threads.net" || host == "threads.com":
		return len(segments) == 1 && strings.HasPrefix(segments[0], "@")
	case host == "reddit.com" || host == "old.reddit.com":
		return len(segments) == 2 && (strings.EqualFold(segments[0], "user") || strings.EqualFold(segments[0], "u"))
	case host == "t.me" || host == "telegram.me":
		return len(segments) == 1
	}
	return false
}

// messagingHosts are platforms where a stranger can message an account
// directly (a DM, chat or InMail).
var messagingHosts = map[string]bool{
	"instagram.com": true, "facebook.com": true, "linkedin.com": true, "x.com": true,
	"twitter.com": true, "tiktok.com": true, "threads.net": true, "threads.com": true,
	"bsky.app": true, "reddit.com": true, "t.me": true, "telegram.me": true,
}

// Messaging reports whether a URL is on a platform with direct messages.
func Messaging(raw string) bool {
	return messagingHosts[RegisteredDomain(raw)]
}

// RegisteredDomain is the URL's registrable domain, such as instagram.com
// for www.instagram.com, so two accounts on one site count as one site.
func RegisteredDomain(raw string) string {
	host, _ := parts(raw)
	if host == "" {
		return ""
	}
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		host = d
	}
	if host == "twitter.com" {
		return "x.com"
	}
	return host
}

func parts(raw string) (string, []string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", nil
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(u.Hostname(), "www."), "."))
	host = strings.TrimPrefix(host, "m.")
	var segments []string
	for _, part := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if part != "" {
			segments = append(segments, part)
		}
	}
	return host, segments
}
