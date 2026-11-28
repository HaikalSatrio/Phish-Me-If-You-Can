package collector

import (
	"strings"

	"golang.org/x/net/html"
)

func pageBarrierDetail(doc *html.Node) string {
	detail, title := "", ""
	hasArticle := false
	hasCFWidget := false
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if ignoredProfileNode(n) && !(n.Type == html.ElementNode && n.Data == "form" && !hiddenBarrierForm(n)) {
			return
		}
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
			text.WriteByte(' ')
		}
		if n.Type == html.ElementNode {
			if n.Data == "article" {
				hasArticle = true
			}
			if n.Data == "title" || n.Data == "h1" {
				title += " " + strings.ToLower(profileFieldText(n))
			}
			id := strings.ToLower(attr(n, "id"))
			if id == "cf-chl-widget" {
				hasCFWidget = true
			}
			if n.Data == "form" && id == "challenge-form" || id == "challenge-running" {
				detail = "CAPTCHA challenge detected; use the service's normal verification interface or supply another permitted public source"
			}
			if detail == "" && n.Data == "input" && strings.EqualFold(attr(n, "type"), "password") {
				detail = "Login required; use an authorized API or supply another permitted public source"
			}
			if detail == "" && n.Data == "a" && strings.Contains(attr(n, "href"), "/httpservice/retry/enablejs") {
				detail = "JavaScript verification required; use the normal service interface or another permitted public source"
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if detail != "" {
		return detail
	}
	if hasCFWidget && (strings.Contains(title, "just a moment") || strings.Contains(title, "security check") || strings.Contains(title, "verify")) {
		return "CAPTCHA challenge detected; use the normal verification interface or another permitted public source"
	}
	visible := strings.ToLower(strings.Join(strings.Fields(text.String()), " "))
	for _, gate := range []struct{ phrase, message string }{
		{"unusual traffic from your computer network", "Automated access challenge detected; use the normal service interface or another permitted public source"},
		{"verify you are human", "CAPTCHA challenge detected; use the normal verification interface or another permitted public source"},
		{"enable javascript to continue", "JavaScript verification required; use the normal service interface or another permitted public source"},
		{"before you continue to google", "Consent required; use the normal service interface or another permitted public source"},
		{"access denied", "Access restricted by the source; supply another permitted public source"},
	} {
		if strings.Contains(visible, gate.phrase) && (!hasArticle || strings.Contains(title, gate.phrase)) {
			return gate.message
		}
	}
	return ""
}

func hiddenBarrierForm(n *html.Node) bool {
	for _, a := range n.Attr {
		if a.Key == "hidden" || a.Key == "aria-hidden" && strings.EqualFold(a.Val, "true") {
			return true
		}
	}
	style := strings.ToLower(strings.Join(strings.Fields(attr(n, "style")), ""))
	return strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden")
}
