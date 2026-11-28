package identity

import "testing"

func TestReviewLinkKeysSupportKnownAccountAliasesOnly(t *testing.T) {
	for _, pair := range [][2]string{
		{"https://www.instagram.com/Mira_Alt/", "https://instagram.com/mira_alt"},
		{"https://twitter.com/mira", "https://x.com/mira"},
		{"https://threads.net/@mira", "https://www.threads.com/@mira"},
		{"https://id.linkedin.com/in/mira", "https://www.linkedin.com/in/mira"},
	} {
		if reviewURLKey(pair[0]) != reviewURLKey(pair[1]) {
			t.Fatalf("known route alias lost proof: %v", pair)
		}
	}
	for _, pair := range [][2]string{
		{"https://instagram.com/mira", "https://instagram.com/other"},
		{"https://instagram.com.evil.test/mira", "https://instagram.com/mira"},
		{"https://site.example/Person", "https://site.example/person"},
		{"https://site.example:80/person", "https://site.example:443/person"},
	} {
		if reviewURLKey(pair[0]) == reviewURLKey(pair[1]) {
			t.Fatalf("different sources shared a proof key: %v", pair)
		}
	}
}
