package collector

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDetectChallengeClassifiesInterstitials(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"cloudflare turnstile 403", 403, `<title>Just a moment...</title><div id="cf-chl-widget"></div>`, challengeCaptcha},
		{"recaptcha 200", 200, `<form id="challenge-form"><div class="g-recaptcha"></div></form>`, challengeCaptcha},
		{"hcaptcha 200", 200, `<div class="h-captcha"></div>`, challengeCaptcha},
		{"js check 200", 200, `<title>Just a moment</title><noscript>Enable JavaScript and cookies to continue</noscript>`, challengeJavaScript},
		{"incapsula 403", 403, `<script src="/_incapsula_resource?..."></script>`, challengeJavaScript},
		{"google consent", 200, `<form action="consent"><input type="submit" id="L2AGLb">Before you continue to Google</form>`, challengeConsent},
		{"login wall", 200, `<form><input type="password" name="pass"></form>`, challengeLogin},
		{"bare 403", 403, ``, challengeNone},
		{"bare 429", 429, ``, challengeNone},
		{"plain page", 200, `<html><body><p>hello</p></body></html>`, challengeNone},
		{"article about captcha", 200, `<html><body><article>` + strings.Repeat("CAPTCHA research text ", 400) + `</article></body></html>`, challengeNone},
	}
	for _, c := range cases {
		if got := detectChallenge(c.status, []byte(c.body)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPageLooksSolvedRejectsOngoingChallenges(t *testing.T) {
	if pageLooksSolved(`<html><head><title>Just a moment...</title></head><body></body></html>`) {
		t.Fatal("a Cloudflare interstitial read as solved")
	}
	if pageLooksSolved(``) {
		t.Fatal("an empty document read as solved")
	}
	if !pageLooksSolved(`<html><head><title>Example</title></head><body><p>content</p></body></html>`) {
		t.Fatal("a real page did not read as solved")
	}
}

func TestClearanceJarPersistsAndMatchesDomain(t *testing.T) {
	dir := t.TempDir()
	jar := newClearanceJar(dir)
	u, _ := url.Parse("https://html.duckduckgo.com/html/")
	jar.SetCookies(u, []*http.Cookie{{Name: "clearance", Value: "abc", Path: "/"}})
	// A parent-domain cookie covers subdomains; a sibling host does not match.
	parent, _ := url.Parse("https://duckduckgo.com/")
	jar.SetCookies(parent, []*http.Cookie{{Name: "cf", Value: "x", Domain: "duckduckgo.com", Path: "/"}})

	// A new jar over the same directory sees every cookie: the clearance
	// survives between runs, which is what keeps a browser launch off the
	// hot path.
	fresh := newClearanceJar(dir)
	// A subdomain request sees its own cookie and the parent-domain one.
	cookies := fresh.Cookies(u)
	if len(cookies) != 2 {
		t.Fatalf("cookies did not persist: %+v", cookies)
	}
	found := map[string]bool{}
	for _, c := range cookies {
		found[c.Name] = true
	}
	if !found["clearance"] || !found["cf"] {
		t.Fatalf("missing a persisted cookie: %+v", cookies)
	}
	if !fresh.hasClearance("html.duckduckgo.com") {
		t.Fatal("hasClearance missed a stored cookie")
	}
	other, _ := url.Parse("https://example.com/")
	if len(fresh.Cookies(other)) != 0 {
		t.Fatal("a cookie leaked to an unrelated host")
	}
}

func TestClearanceJarDropsExpiredAndDeleted(t *testing.T) {
	dir := t.TempDir()
	jar := newClearanceJar(dir)
	u, _ := url.Parse("https://example.com/")
	jar.SetCookies(u, []*http.Cookie{
		{Name: "old", Value: "1", Path: "/", Expires: time.Now().Add(-time.Hour)},
		{Name: "live", Value: "2", Path: "/"},
	})
	cookies := jar.Cookies(u)
	if len(cookies) != 1 || cookies[0].Name != "live" {
		t.Fatalf("expired cookie kept: %+v", cookies)
	}
	jar.SetCookies(u, []*http.Cookie{{Name: "live", Value: "", Path: "/", MaxAge: -1}})
	if len(jar.Cookies(u)) != 0 {
		t.Fatal("a deleted cookie stayed in the jar")
	}
}

func TestClearanceJarIgnoresCorruptFile(t *testing.T) {
	dir := t.TempDir()
	jar := newClearanceJar(dir)
	if err := os.MkdirAll(filepath.Join(dir, "cookies"), 0700); err != nil {
		t.Fatal(err)
	}
	path := jar.path("example.com")
	if err := os.WriteFile(path, []byte("{not json"), 0600); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("https://example.com/")
	if len(jar.Cookies(u)) != 0 {
		t.Fatal("a corrupt jar produced cookies")
	}
}

func TestReadPublicPlainReportsChallengeKind(t *testing.T) {
	client := mockClient(`<title>Just a moment</title><div id="challenge-running"></div>`, "text/html", 403)
	_, status, _, _, _, kind := readPublicPlain(context.Background(), client, "https://example.com/page", nil)
	if status != "BLOCKED" || kind != challengeCaptcha {
		t.Fatalf("status=%s kind=%s", status, kind)
	}
}

func TestSolverOffKeepsBlockedBehaviour(t *testing.T) {
	client := mockClient(`<div id="cf-chl-widget"></div>`, "text/html", 403)
	// No solver in the context: the page must stay BLOCKED, exactly as before.
	_, status, detail, _, _ := readPublicOnce(context.Background(), client, "https://example.com/page", nil)
	if status != "BLOCKED" || !strings.Contains(detail, "CAPTCHA") {
		t.Fatalf("status=%s detail=%s", status, detail)
	}
}

func TestLoginWallIsNeverSolved(t *testing.T) {
	// A password field means the page wants credentials; the solver must not
	// even be consulted, whatever the mode says.
	solver := SolverOptions{Mode: "auto", Browser: "definitely-not-a-browser"}
	ctx := WithSolver(context.Background(), &solver, newClearanceJar(t.TempDir()))
	client := mockClient(`<form><input type="password"></form><div class="g-recaptcha"></div></form>`, "text/html", 200)
	_, status, _, _, _ := readPublicOnce(ctx, client, "https://example.com/page", nil)
	if status != "BLOCKED" {
		t.Fatalf("login wall solved: %s", status)
	}
}

func TestSolverOptionsValidation(t *testing.T) {
	for _, bad := range []SolverOptions{
		{Mode: "aggressive"},
		{WaitSeconds: 61},
		{MaxNavigations: 11},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("accepted invalid solver options: %+v", bad)
		}
	}
	if err := (SolverOptions{Mode: "auto"}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSolveOnceRejectsNonPublicTarget(t *testing.T) {
	opts := SolverOptions{Mode: "auto", Browser: "unused"}
	if r, _ := opts.solveOnce(context.Background(), "http://127.0.0.1/private", nil); r.OK {
		t.Fatal("solver accepted a loopback address")
	}
}
