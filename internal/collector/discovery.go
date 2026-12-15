package collector

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"golang.org/x/net/html"
)

type DuckDuckGo struct {
	client   *http.Client
	endpoint string
}

func NewDuckDuckGo(timeout time.Duration) *DuckDuckGo {
	return &DuckDuckGo{publicClient(timeout), "https://html.duckduckgo.com/html/"}
}

func (d *DuckDuckGo) Collect(ctx context.Context, q Query) Result {
	r := Result{Status: "FAILED", Incomplete: true}
	if !validIdentityQuery(q) || q.Budget < 1 || q.Limit < 1 || q.Limit > 20 {
		r.Events = append(r.Events, Event{"duckduckgo:input", "FAILED", "Name or username and valid limits required"})
		return r
	}
	platforms := []Platform{{Name: "web"}}
	if q.Platform != "" {
		platforms = nil
		for _, p := range Platforms() {
			if q.Platform == "all" || q.Platform == p.Name {
				platforms = append(platforms, p)
			}
		}
	}
	if len(platforms) == 0 {
		r.Events = append(r.Events, Event{"duckduckgo:input", "FAILED", "Unknown platform"})
		return r
	}
	seen := map[string]bool{}
	blocked := false
	for _, p := range platforms {
		op := "duckduckgo:" + p.Name
		if blocked || ctx.Err() != nil || r.Requests >= q.Budget || len(r.Profiles) >= q.Limit {
			r.Events = append(r.Events, Event{op, "NOT_CHECKED", "Restriction, cancellation, or collection limit reached"})
			continue
		}
		if r.Requests > 0 {
			timer := time.NewTimer(2 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				r.Events = append(r.Events, Event{op, "NOT_CHECKED", "Cancelled"})
				continue
			case <-timer.C:
			}
		}
		query := discoveryPhrase(q)
		if len(p.Domains) > 0 {
			query += " (site:" + strings.Join(p.Domains, " OR site:") + ")"
		}
		raw := d.endpoint + "?" + url.Values{"q": {query}}.Encode()
		body, status, detail, _ := readPublic(ctx, d.client, raw, nil)
		r.Requests++
		if status != "SUCCESS" {
			r.Status = status
			blocked = status == "BLOCKED"
			r.Events = append(r.Events, Event{op, status, detail})
			continue
		}
		profiles, status := parseDuckDuckGo(body, raw, q, p.Name)
		if status == "BLOCKED" {
			cooldownAccess(ctx, raw, 15*time.Minute, "search challenge page")
		}
		r.Status = status
		blocked = status == "BLOCKED"
		rankResults(profiles, q)
		for _, profile := range profiles {
			if !seen[profile.URL] && len(r.Profiles) < q.Limit {
				seen[profile.URL] = true
				r.Profiles = append(r.Profiles, profile)
			}
		}
		r.Events = append(r.Events, Event{op, status, "Public HTML index; matched links require identity review. Challenges and unknown layouts are not account absence."})
	}
	if len(r.Profiles) > 0 {
		r.Status = "SUCCESS"
	}
	return r
}

func parseDuckDuckGo(body []byte, source string, q Query, platform string) ([]Profile, string) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, "FAILED"
	}
	if blockedPage(doc) {
		return nil, "BLOCKED"
	}
	profiles := []Profile{}
	challenge := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (attr(n, "id") == "challenge-form" || attr(n, "id") == "anomaly-modal") {
			challenge = true
		}
		if n.Type == html.ElementNode && n.Data == "a" && hasClass(n, "result__a") {
			link := attr(n, "href")
			u, err := url.Parse(link)
			if err == nil {
				if target := u.Query().Get("uddg"); target != "" {
					link = target
				}
				u, err = cleanURL(link)
			}
			title, snippet := nodeText(n), ""
			for parent := n.Parent; parent != nil; parent = parent.Parent {
				if hasClass(parent, "result") {
					snippet = nodeText(parent)
					break
				}
			}
			if err == nil && (platform == "web" || platformFor(u.Hostname()) == platform) && relevantSearchResult(q, u.String(), title, snippet) {
				profiles = append(profiles, indexedProfile(q, u.String(), source, title, snippet))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if challenge {
		return nil, "BLOCKED"
	}
	if len(profiles) == 0 {
		return nil, "FAILED"
	}
	return profiles, "SUCCESS"
}

type Discovery struct {
	providers []Collector
	page      Collector
}

func NewDiscovery(timeout time.Duration) *Discovery {
	local, _ := NewSearXNG("http://127.0.0.1:8888", timeout)
	return &Discovery{[]Collector{local, NewDuckDuckGo(timeout), NewBing(timeout), NewWikipedia(timeout)}, NewPublicPage(timeout, nil)}
}

func (d *Discovery) Collect(ctx context.Context, q Query) Result {
	r := Result{Status: "FAILED", Incomplete: true}
	if q.Budget < 1 || q.Limit < 1 || q.Limit > 20 {
		r.Events = []Event{{"web:input", "FAILED", "Valid request and candidate budgets required"}}
		return r
	}
	if q.Focused {
		q.Limit = max(q.Limit, min(80, q.Budget))
	}
	accounts, err := NormalizeAccounts(q.Accounts)
	if err != nil {
		r.Events = []Event{{"web:input", "FAILED", err.Error()}}
		return r
	}
	q.Accounts = accounts
	if _, err := domain.NormalizeEmailClue(q.Email); err != nil {
		r.Events = []Event{{"web:input", "FAILED", err.Error()}}
		return r
	}
	if _, err := domain.NormalizeOrganizations(q.Organizations); err != nil {
		r.Events = []Event{{"web:input", "FAILED", err.Error()}}
		return r
	}
	seen := map[string]int{}
	attempted := map[string]bool{}
	unavailable := map[int]bool{}
	status := "FAILED"
	for _, anchor := range discoveryAnchors(q) {
		key := discoveryURLKey(anchor.URL)
		if attempted[key] {
			continue
		}
		if ctx.Err() != nil || r.Requests >= q.Budget || len(r.Profiles) >= q.Limit {
			if q.Focused {
				r.Research = append(r.Research, domain.ResearchStep{Action: "pending_page", URL: anchor.URL, Reason: "seed not checked within the collection limit", Status: "NOT_CHECKED"})
			}
			r.Events = append(r.Events, Event{"web:anchor", "NOT_CHECKED", "Account or URL clue not fetched: budget, candidate limit, or cancellation"})
			continue
		}
		attempted[key] = true
		anchor.DiscoverAccounts, anchor.Name = q.DiscoverAccounts, q.Name
		// Only the pages the operator chose get the long Instagram read;
		// accounts found along the way keep the short sample.
		if !anchor.Derived {
			anchor.InstagramPosts, anchor.InstagramAfter = q.InstagramPosts, q.InstagramAfter
			anchor.SocialPosts = q.SocialPosts
			anchor.GitHubCommits = q.GitHubCommits
		}
		part := d.collectAnchor(ctx, anchor, q.Budget-r.Requests)
		if q.Focused {
			r.Research = append(r.Research, domain.ResearchStep{Action: "fetch_seed", URL: anchor.URL, Reason: "inspect supplied public page before expanding to linked sources", Status: part.Status, Requests: part.Requests})
		}
		r.Requests += part.Requests
		r.Access = append(r.Access, part.Access...)
		r.Events = append(r.Events, part.Events...)
		status = part.Status
		for _, p := range part.Profiles {
			key = discoveryURLKey(p.URL)
			attempted[key] = true
			if i, ok := seen[key]; ok {
				mergeProfileFacts(&r.Profiles[i], p)
				continue
			}
			seen[key] = len(r.Profiles)
			p.DiscoveryBasis = "supplied public account or URL clue; ownership unverified"
			r.Profiles = append(r.Profiles, p)
		}
	}
	if q.DiscoverAccounts {
		d.followResearchLinks(ctx, q, &r, attempted, seen, 2)
	}
	research := q.Budget >= 8 && (len(q.Accounts) > 0 || q.URL != "" || q.Username != "")
	biography := q.Budget >= 8 && q.Limit >= 3 && q.Platform == "" && strings.TrimSpace(q.Name) != "" && !q.Focused
	if research && strings.TrimSpace(q.Name) == "" {
		d.followResearchLinks(ctx, q, &r, attempted, seen, 3)
	}
	// A name search keeps a few review slots for the handles the subject's own
	// pages carry, so the accounts they publish elsewhere can still be found
	// instead of every slot going to namesakes from the index.
	handleReserve := 0
	if !q.Focused && q.DiscoverAccounts && q.Name != "" && q.Username == "" && len(q.Accounts) == 0 && q.URL == "" && q.Limit >= 6 {
		handleReserve = 3
	}
	// The stages before the handle search must leave those slots empty, so a
	// fuller name or a guessed handle cannot fill them with more namesakes.
	handleStage := q
	handleStage.Limit = max(1, q.Limit-handleReserve)
	reserve := 0
	if research {
		reserve = min(6, (q.Budget-r.Requests)/2)
	}
	if biography && !research {
		reserve = 2
	}
	for providerIndex, provider := range d.providers {
		for _, query := range discoveryQueries(q) {
			if unavailable[providerIndex] {
				break
			}
			if ctx.Err() != nil || r.Requests >= q.Budget || len(r.Profiles) >= q.Limit {
				break
			}
			next := query
			next.Budget -= r.Requests + reserve
			if research || biography {
				perProvider := 2
				if q.Focused {
					// Focused phrases are all narrow, so let each provider run three.
					perProvider = 3
				}
				if shortContextName(q) {
					// A short name's phrases all carry the company or site, so
					// they are narrow like a focused search. The extra request
					// leaves room to retry the primary phrase after a transient
					// upstream timeout instead of ending with nothing found.
					perProvider = 3
				}
				next.Budget = min(perProvider, next.Budget)
			}
			next.Limit = q.Limit - len(r.Profiles) - handleReserve
			next.Limit = min(20, next.Limit)
			if (research || biography) && q.Limit > 2 {
				next.Limit--
			}
			if len(q.Accounts) > 0 && q.Name != "" && next.Username != "" {
				next.Limit = min(1, next.Limit)
			}
			if next.Budget < 1 || next.Limit < 1 {
				break
			}
			part := provider.Collect(ctx, next)
			if q.Focused {
				r.Research = append(r.Research, domain.ResearchStep{Action: "search_index", Query: strings.Join(searchPhrases(next), " · "), Reason: "planned public-index phrases; provider diagnostics record execution and limits", Status: part.Status, Requests: part.Requests})
			}
			unavailable[providerIndex] = operationalFailure(part)
			r.Requests += part.Requests
			r.Events = append(r.Events, part.Events...)
			if part.Status == "BLOCKED" {
				status = "BLOCKED"
			} else if part.Status == "EMPTY" && status != "BLOCKED" {
				status = "EMPTY"
			}
			for _, profile := range part.Profiles {
				if len(r.Profiles) >= q.Limit {
					break
				}
				key := discoveryURLKey(profile.URL)
				if key == "" {
					continue
				}
				if i, ok := seen[key]; ok {
					mergeProfileFacts(&r.Profiles[i], profile)
					continue
				}
				seen[key] = len(r.Profiles)
				r.Profiles = append(r.Profiles, profile)
			}
		}
	}
	// A short keyword such as a given name cannot reach pages that only use the
	// person's full name. Once indexed titles state a fuller name for the
	// keyword, search again with that name so biography, news, and institutional
	// pages become reachable. The keyword itself stays the search input.
	if shortContextName(q) && !q.Focused {
		d.expandShortName(ctx, handleStage, &r, seen, unavailable, reserve)
	}
	if !q.Focused {
		d.checkNameHandles(ctx, handleStage, &r, attempted, seen)
		d.checkGitHubHandles(ctx, handleStage, &r, attempted, seen)
	}
	if biography {
		d.findBiography(ctx, handleStage, &r, seen, unavailable)
	}
	if len(r.Profiles) > 0 {
		status = "SUCCESS"
	}
	r.Status = status
	rankResults(r.Profiles, q)
	for i := range r.Profiles {
		p := &r.Profiles[i]
		op := fmt.Sprintf("web:page:%d", i+1)
		if attempted[discoveryURLKey(p.URL)] {
			continue
		}
		if ctx.Err() != nil || r.Requests >= q.Budget {
			r.Events = append(r.Events, Event{op, "NOT_CHECKED", "Page fetch budget or session time exhausted"})
			continue
		}
		attempted[discoveryURLKey(p.URL)] = true
		page := d.page.Collect(ctx, Query{URL: p.URL, Name: q.Name, Budget: q.Budget - r.Requests, Limit: 1, DiscoverAccounts: q.DiscoverAccounts})
		if q.Focused {
			r.Research = append(r.Research, domain.ResearchStep{Action: "fetch_result", URL: p.URL, Reason: "inspect indexed page for source text and public links", Status: page.Status, Requests: page.Requests})
		}
		r.Requests += page.Requests
		r.Access = append(r.Access, page.Access...)
		for _, event := range page.Events {
			if strings.HasPrefix(event.Operation, "instagram:") || strings.HasPrefix(event.Operation, "social:") {
				r.Events = append(r.Events, event)
			}
		}
		detail := "Destination extraction failed; indexed evidence retained"
		if len(page.Events) > 0 {
			detail = page.Events[len(page.Events)-1].Detail
		}
		r.Events = append(r.Events, Event{op, page.Status, detail})
		if len(page.Profiles) == 0 {
			continue
		}
		observed := page.Profiles[0]
		attempted[discoveryURLKey(observed.URL)] = true
		mergeProfileFacts(p, observed)
	}
	if handleReserve > 0 {
		d.searchObservedHandles(ctx, q, &r, attempted, seen)
	}
	// Rebuild after ranking so URL indexes still point at the right documents.
	seen = map[string]int{}
	for i, p := range r.Profiles {
		seen[discoveryURLKey(p.URL)] = i
	}
	if research {
		d.researchQueries(ctx, q, &r, attempted, seen, unavailable)
	}
	maxSteps := 4
	if q.Focused {
		maxSteps = q.Budget
	}
	d.followResearchLinks(ctx, q, &r, attempted, seen, maxSteps)
	if q.Focused {
		// The confirmed pages and their links come first; guessed handles
		// get only what is left of the budget.
		d.checkNameHandles(ctx, q, &r, attempted, seen)
		d.checkGitHubHandles(ctx, q, &r, attempted, seen)
		pending := map[string]bool{}
		for _, p := range focusedProfiles(r.Profiles, q) {
			for _, link := range researchLinks(p) {
				key := discoveryURLKey(link.URL)
				if attempted[key] || pending[key] {
					continue
				}
				pending[key] = true
				r.Research = append(r.Research, domain.ResearchStep{Action: "pending_page", FromURL: p.URL, URL: link.URL, Reason: "collection budget, candidate limit, or deadline reached; rerun Deep Search to continue", Status: "NOT_CHECKED"})
			}
		}
	}
	if len(r.Profiles) > 0 {
		r.Status = "SUCCESS"
	} else {
		// An empty fallback cannot establish absence when another source failed.
		for _, event := range r.Events {
			if event.Status == "BLOCKED" {
				r.Status = "BLOCKED"
				break
			}
			if event.Status == "FAILED" {
				r.Status = "FAILED"
			}
		}
	}
	return r
}
