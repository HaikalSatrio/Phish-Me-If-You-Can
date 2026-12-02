package collector

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// nearNameReason marks account links found in the same page block as the
// subject's name, such as an article that names a person and links their
// Instagram. The link is a clue for review, never proof of ownership.
const nearNameReason = "public account link next to the subject's name on this page"

var emailPattern = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9._%+-]{0,63}@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9-]{1,63})*\.[A-Za-z]{2,24}`)

const maxContactBlock = 700

// subjectContacts returns email addresses and public account links that
// appear in the smallest page block (up to maxContactBlock characters of text)
// that also contains the subject's full name. Navigation, footers, forms, and
// hidden nodes are skipped, so a site's own contact details are not attributed
// to the person.
func subjectContacts(doc *html.Node, base *url.URL, name string) (emails, accounts []string) {
	want := searchWords(MatchName(name))
	if len(strings.Fields(want)) < 1 || len(want) < 4 {
		return nil, nil
	}
	seenEmail, seenAccount := map[string]bool{}, map[string]bool{}
	nearName := func(n *html.Node) bool {
		for block, depth := n, 0; block != nil && depth < 6; block, depth = block.Parent, depth+1 {
			if block.Type != html.ElementNode {
				continue
			}
			text := nodeText(block)
			if len(text) > maxContactBlock {
				return false
			}
			if strings.Contains(" "+searchWords(text)+" ", " "+want+" ") {
				return true
			}
			// A block with its own heading belongs to someone or something
			// else, such as the next speaker on the same page.
			if hasHeading(block) {
				return false
			}
		}
		return false
	}
	addEmail := func(raw string) {
		email := strings.ToLower(strings.Trim(raw, ".,;:()[]<>\"'"))
		for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".js", ".css"} {
			if strings.HasSuffix(email, ext) {
				return
			}
		}
		if len(emails) < 5 && !seenEmail[email] && emailPattern.MatchString(email) {
			seenEmail[email] = true
			emails = append(emails, email)
		}
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if ignoredProfileNode(n) {
			return
		}
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" {
					return
				}
			}
			switch n.Data {
			case "script", "style", "template", "footer", "nav", "form", "header", "noscript":
				return
			}
			if n.Data == "a" {
				href := strings.TrimSpace(attr(n, "href"))
				if strings.HasPrefix(strings.ToLower(href), "mailto:") && nearName(n) {
					address := strings.SplitN(href[len("mailto:"):], "?", 2)[0]
					if decoded, err := url.PathUnescape(address); err == nil {
						addEmail(decoded)
					}
				} else if ref, err := url.Parse(href); err == nil && href != "" {
					raw := base.ResolveReference(ref).String()
					if _, _, ok := publicAccountRoute(raw); ok && nearName(n) {
						if u, err := cleanURL(raw); err == nil && len(accounts) < 5 && !seenAccount[discoveryURLKey(u.String())] {
							seenAccount[discoveryURLKey(u.String())] = true
							accounts = append(accounts, u.String())
						}
					}
				}
			}
		}
		if n.Type == html.TextNode && strings.Contains(n.Data, "@") {
			if found := emailPattern.FindAllString(n.Data, 5); len(found) > 0 && nearName(n) {
				for _, email := range found {
					addEmail(email)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return emails, accounts
}

func hasHeading(n *html.Node) bool {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			return true
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if hasHeading(c) {
			return true
		}
	}
	return false
}
