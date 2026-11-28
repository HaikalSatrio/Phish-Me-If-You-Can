package collector

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAccessBarriersProduceDiagnosticsWithoutEvidence(t *testing.T) {
	for _, tc := range []struct{ body, reason string }{
		{`<title>Security check</title><form id="challenge-form"><div class="h-captcha"></div></form>`, "CAPTCHA"},
		{`<title>Just a moment</title><div id="challenge-running"></div>`, "CAPTCHA"},
		{`<form><input type="password"></form>`, "Login required"},
		{`<p>enable javascript to continue</p>`, "JavaScript"},
		{`<p>before you continue to google</p>`, "Consent"},
	} {
		page := NewPage(time.Second)
		page.client = mockClient(tc.body, "text/html", 200)
		r := page.Collect(context.Background(), Query{URL: "https://profiles.example/mira", Budget: 1, DiscoverAccounts: true})
		if r.Status != "BLOCKED" || r.Requests != 1 || len(r.Profiles) != 0 || len(r.Events) == 0 || !strings.Contains(r.Events[0].Detail, tc.reason) {
			t.Fatalf("barrier was treated as evidence or retried: %+v", r)
		}
	}
}

func TestCaptchaArticlesAndHiddenWidgetsAreNotAccessBarriers(t *testing.T) {
	for _, body := range []string{
		`<title>How CAPTCHAs work</title><article>Some sites say verify you are human. This article discusses CAPTCHA designs.</article>`,
		`<title>Mira Chen</title><main>Public biography.</main><form hidden><input type="password"></form>`,
		`<title>Mira Chen</title><main>Public biography.</main><div hidden id="challenge-running"></div>`,
		`<title>Mira Chen</title><main>Public biography.</main><form><div class="g-recaptcha"></div><button>Contact</button></form>`,
		`<title>Mira Chen</title><main>Public biography.</main><form><div id="cf-chl-widget"></div><button>Contact</button></form>`,
	} {
		page := NewPage(time.Second)
		page.client = mockClient(body, "text/html", 200)
		r := page.Collect(context.Background(), Query{URL: "https://profiles.example/mira", Budget: 1})
		if r.Status != "SUCCESS" || len(r.Profiles) != 1 {
			t.Fatalf("public content was blocked by an unrelated widget: %+v", r)
		}
	}
}
