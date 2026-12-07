package collector

import "strings"

type Platform struct {
	Name    string
	Domains []string
	Mode    string
}

func Platforms() []Platform {
	return []Platform{
		{"devto", []string{"dev.to"}, "public profile API and direct HTML, indexed discovery"},
		{"instagram", []string{"instagram.com"}, "indexed discovery, public page metadata, and public post captions"},
		{"facebook", []string{"facebook.com"}, "indexed discovery and public page metadata; posts need login, reported BLOCKED"},
		{"linkedin", []string{"linkedin.com"}, "indexed discovery and public page metadata"},
		{"x", []string{"x.com", "twitter.com"}, "indexed discovery and public page metadata; posts need login, reported BLOCKED"},
		{"tiktok", []string{"tiktok.com"}, "indexed discovery and public page metadata"},
		{"youtube", []string{"youtube.com"}, "indexed discovery and public page metadata"},
		{"threads", []string{"threads.com", "threads.net"}, "indexed discovery and public page metadata; posts need login, reported BLOCKED"},
		{"reddit", []string{"reddit.com"}, "public submitted-post API, indexed discovery"},
		{"pinterest", []string{"pinterest.com"}, "indexed discovery and public page metadata"},
		{"bluesky", []string{"bsky.app"}, "public author-feed API, indexed discovery"},
		{"mastodon", []string{"mastodon.social"}, "indexed discovery for this instance; other instances via URL"},
		{"github", []string{"github.com"}, "public profile API, indexed discovery"},
	}
}

func platformFor(host string) string {
	host = strings.ToLower(host)
	for _, p := range Platforms() {
		for _, d := range p.Domains {
			if host == d || strings.HasSuffix(host, "."+d) {
				return p.Name
			}
		}
	}
	return "web"
}
