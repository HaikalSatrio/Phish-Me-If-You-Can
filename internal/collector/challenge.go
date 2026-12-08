package collector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// challengeKinds names the barriers a page can put between a collector and the
// content. The names are deliberately coarser than the human messages in
// pageBarrierDetail: the solver only needs to know which shape of challenge it
// is looking at, not how to describe it.
const (
	challengeNone       = ""
	challengeCaptcha    = "CAPTCHA"
	challengeJavaScript = "JAVASCRIPT"
	challengeLogin      = "LOGIN"
	challengeConsent    = "CONSENT"
)

// challengeMarkers are body fragments that only appear on an interstitial.
// They are matched against the raw bytes so detection stays cheap on the
// hundred pages a search reads, where a full HTML parse per response would
// dominate the run.
var challengeMarkers = []struct {
	phrase string
	kind   string
}{
	{"cf-chl-widget", challengeCaptcha},
	{"challenge-platform", challengeCaptcha},
	{"challenge-running", challengeCaptcha},
	{"challenge-form", challengeCaptcha},
	{"g-recaptcha", challengeCaptcha},
	{"h-captcha", challengeCaptcha},
	{"cf-turnstile", challengeCaptcha},
	{"_cf_chl_opt", challengeCaptcha},
	{"verify you are human", challengeCaptcha},
	{"checking your browser", challengeCaptcha},
	{"enable javascript and cookies to continue", challengeJavaScript},
	{"just a moment", challengeJavaScript},
	{"_incapsula_resource", challengeJavaScript},
	{"px-captcha", challengeCaptcha},
	{"unusual traffic from your computer network", challengeCaptcha},
	{"before you continue to google", challengeConsent},
}

// detectChallenge classifies an interstitial from its status and body.
//
// A solve is only worth a browser launch when the page is a challenge rather
// than a hard refusal: a login wall or a plain 403 policy denial has nothing
// to solve, and a CAPTCHA page reached with a 200 is still a challenge.
func detectChallenge(status int, body []byte) string {
	if len(body) == 0 {
		if status == 403 || status == 429 || status == 503 {
			return "" // a refusal without a challenge page: nothing to solve
		}
		return challengeNone
	}
	window := body
	if len(window) > 256<<10 {
		window = window[:256<<10]
	}
	lower := bytes.ToLower(window)

	// A page that delivered its content is never a challenge, whatever
	// widgets it carries. A contact form with a reCAPTCHA, a hidden login
	// form in a footer, and a profile page that merely mentions CAPTCHAs all
	// look like challenges to a byte scan, so the structural check comes
	// first: a real page has a content container and a challenge interstitial
	// does not.
	if bytes.Contains(lower, []byte("<article")) || bytes.Contains(lower, []byte("<main")) {
		return challengeNone
	}
	// An interstitial is small. A long body with no content container is an
	// unusual layout, not something to burn a browser launch on.
	if len(window) > 64<<10 {
		return challengeNone
	}
	// A password field on a short, content-free page is a login wall: the
	// page wants credentials and no solve opens it.
	if isLoginWall(lower) {
		return challengeLogin
	}
	for _, marker := range challengeMarkers {
		if bytes.Contains(lower, []byte(marker.phrase)) {
			return marker.kind
		}
	}
	return challengeNone
}

// isLoginWall reports whether the challenge markup sits next to a password
// field, which means the page wants credentials and no amount of solving will
// open it.
func isLoginWall(lower []byte) bool {
	return bytes.Contains(lower, []byte(`type="password"`)) || bytes.Contains(lower, []byte(`type=password`))
}

// solveTarget normalises an address for the browser. The solver receives the
// same URL the collector requested, already checked for a public destination.
func solveTarget(raw string) (*url.URL, error) {
	u, err := cleanURL(raw)
	if err != nil {
		return nil, err
	}
	u.Fragment = ""
	return u, nil
}

// pageLooksSolved reports whether a rendered document is real content rather
// than a challenge still in progress.
func pageLooksSolved(doc string) bool {
	lower := strings.ToLower(doc)
	if lower == "" {
		return false
	}
	if detectChallenge(200, []byte(lower)) != challengeNone {
		return false
	}
	// A document that still says it is loading is not finished; a Cloudflare
	// interstitial keeps "just a moment" in the title until it clears.
	if strings.Contains(lower, "<title>just a moment") || strings.Contains(lower, "<title>security check") {
		return false
	}
	return true
}

// pageTitle returns the title of an HTML document without parsing twice.
func pageTitle(body []byte) string {
	doc, err := html.Parse(io.LimitReader(bytes.NewReader(body), 512<<10))
	if err != nil {
		return ""
	}
	var title string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if title != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "title" {
			title = nodeText(n)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return strings.TrimSpace(title)
}

// challengeSummary renders a one-line, cookie-free description for the run
// log: which barrier was hit and whether a solver is configured.
func challengeSummary(kind, mode string) string {
	switch {
	case kind == challengeNone:
		return "no challenge detected"
	case kind == challengeLogin:
		return "login required; no CAPTCHA solving applies"
	case mode == "off" || mode == "":
		return kind + " challenge detected; solving is disabled in this configuration"
	default:
		return fmt.Sprintf("%s challenge detected; solver mode %s", kind, mode)
	}
}

// describeChallenge names a barrier in the language the report already uses,
// keeping the existing wording for configuration without a solver.
func describeChallenge(kind string) string {
	switch kind {
	case challengeCaptcha:
		return "CAPTCHA challenge detected; use the service's normal verification interface or supply another permitted public source"
	case challengeJavaScript:
		return "JavaScript verification required; use the normal service interface or another permitted public source"
	case challengeLogin:
		return "Login required; use an authorized API or supply another permitted public source"
	case challengeConsent:
		return "Consent required; use the normal service interface or another permitted public source"
	}
	return ""
}

// jsonString escapes a value for a JavaScript string literal in a Runtime
// evaluate expression.
func jsonString(s string) string {
	encoded, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(encoded)
}
