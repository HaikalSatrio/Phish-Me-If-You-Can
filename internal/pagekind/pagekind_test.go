package pagekind

import "testing"

func TestOutletsAreNeverProfiles(t *testing.T) {
	for _, tc := range []struct {
		url, kind, host, label string
	}{
		{"https://id.wikipedia.org/wiki/Mira_Example", Encyclopedia, "wikipedia.org", "Encyclopedia article"},
		{"https://sport.detik.com/sepakbola/d-1/mira", Press, "detik.com", "News article"},
		{"https://www.kompas.com/read/1", Press, "kompas.com", "News article"},
		{"https://notkompas.com/read/1", "", "", WebPage},
		{"https://mira.example.id/about", "", "", WebPage},
		{"not a url", "", "", WebPage},
	} {
		kind, host := OutletHost(tc.url)
		label, profile := Classify(tc.url)
		if kind != tc.kind || host != tc.host || label != tc.label || profile {
			t.Errorf("%s: outlet %q %q, classified %q %v", tc.url, kind, host, label, profile)
		}
	}
}
