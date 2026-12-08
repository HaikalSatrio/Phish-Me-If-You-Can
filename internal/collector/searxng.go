package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type SearXNGOptions struct {
	Language   string
	Engines    []string
	TimeRange  string
	Pages      int
	SafeSearch int
}

func validSearchToken(s, allowed string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(allowed, r) {
			continue
		}
		return false
	}
	return true
}

func (o SearXNGOptions) Validate() error {
	if o.Pages < 0 || o.Pages > 3 {
		return fmt.Errorf("search_pages must be between 0 and 3")
	}
	if o.SafeSearch < 0 || o.SafeSearch > 2 {
		return fmt.Errorf("searxng_safesearch must be 0, 1, or 2")
	}
	if o.Language != "" && !validSearchToken(o.Language, "-_") {
		return fmt.Errorf("search_language must be a language code such as id-ID or all")
	}
	switch o.TimeRange {
	case "", "day", "week", "month", "year":
	default:
		return fmt.Errorf("search_time_range must be day, week, month, or year")
	}
	for _, engine := range o.Engines {
		if engine != strings.TrimSpace(engine) || !validSearchToken(engine, "_-. ") {
			return fmt.Errorf("searxng_engines entries must be engine names")
		}
	}
	return nil
}

func (o SearXNGOptions) normalized() SearXNGOptions {
	if o.Pages < 1 {
		o.Pages = 1
	}
	if o.Pages > 3 {
		o.Pages = 3
	}
	if o.SafeSearch < 0 || o.SafeSearch > 2 {
		o.SafeSearch = 0
	}
	o.Language = strings.TrimSpace(o.Language)
	o.TimeRange = strings.TrimSpace(o.TimeRange)
	o.Engines = append([]string(nil), o.Engines...)
	return o
}

type SearXNG struct {
	client   *http.Client
	endpoint string
	opts     SearXNGOptions
}

type searchResult struct {
	URL, Title, Content string
}

type searchResponse struct {
	Results      []searchResult
	Unresponsive []json.RawMessage `json:"unresponsive_engines"`
	RequestURL   string            `json:"-"`
}

// unquotePhrase returns the same words without quotes, which is the fallback a
// search engine needs when a quoted exact phrase has no match in its index but
// the words themselves do. It returns "" when the phrase has no quotes.
func unquotePhrase(phrase string) string {
	if !strings.Contains(phrase, `"`) {
		return ""
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(phrase, `"`, " ")), " ")
}

// upstreamTimedOut reports whether a response lost all its engines to a
// transient error (a timeout or connection failure) rather than a suspension
// ("too many requests") that will not clear before the next request. Only a
// transient failure is worth retrying.
func upstreamTimedOut(data searchResponse) bool {
	if len(data.Unresponsive) == 0 {
		return false
	}
	transient := false
	for _, raw := range data.Unresponsive {
		var pair []string
		if json.Unmarshal(raw, &pair) != nil || len(pair) < 2 {
			continue
		}
		reason := strings.ToLower(pair[1])
		if strings.Contains(reason, "suspend") || strings.Contains(reason, "too many") || strings.Contains(reason, "captcha") || strings.Contains(reason, "blocked") {
			return false
		}
		if strings.Contains(reason, "timeout") || strings.Contains(reason, "timed out") || strings.Contains(reason, "connection") || strings.Contains(reason, "temporar") || strings.Contains(reason, "unavailable") {
			transient = true
		}
	}
	return transient
}

// The trusted service URL comes from operator configuration, never a search result.
func NewSearXNG(raw string, timeout time.Duration) (*SearXNG, error) {
	return NewSearXNGWithOptions(raw, timeout, SearXNGOptions{})
}

func NewSearXNGWithOptions(raw string, timeout time.Duration, opts SearXNGOptions) (*SearXNG, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("searxng_url must be a service base URL without credentials, query, or fragment")
	}
	client := publicClient(timeout)
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if local {
		if u.Scheme != "http" && u.Scheme != "https" {
			return nil, fmt.Errorf("SearXNG requires HTTP(S)")
		}
		// Only this fixed loopback service may use non-public addressing.
		client = &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	} else if _, err := cleanURL(raw); err != nil || u.Scheme != "https" {
		return nil, fmt.Errorf("remote SearXNG requires a public HTTPS URL on a standard port")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/search"
	return &SearXNG{client: client, endpoint: u.String(), opts: opts.normalized()}, nil
}

func (s *SearXNG) queryValues(phrase string, page int, suffix string) url.Values {
	values := url.Values{
		"q":          {phrase + suffix},
		"format":     {"json"},
		"categories": {"general"},
		"safesearch": {strconv.Itoa(s.opts.SafeSearch)},
	}
	if s.opts.Language != "" {
		values.Set("language", s.opts.Language)
	}
	if len(s.opts.Engines) > 0 {
		// SearXNG unions explicit engines with category engines when both are sent.
		values.Del("categories")
		values.Set("engines", strings.Join(s.opts.Engines, ","))
	}
	if s.opts.TimeRange != "" {
		values.Set("time_range", s.opts.TimeRange)
	}
	if page > 1 {
		values.Set("pageno", strconv.Itoa(page))
	}
	return values
}

// fetch returns one bounded SearXNG JSON page. sent reports whether the request
// reached the client; false means the URL itself was invalid.
func (s *SearXNG) fetch(ctx context.Context, phrase string, page int, suffix string) (searchResponse, int, bool, error) {
	var data searchResponse
	data.RequestURL = s.endpoint + "?" + s.queryValues(phrase, page, suffix).Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, data.RequestURL, nil)
	if err != nil {
		return data, 0, false, err
	}
	req.Header.Set("Accept", "application/json")
	response, err := doAccess(s.client, req)
	if err != nil {
		return data, 0, true, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return data, response.StatusCode, true, fmt.Errorf("SearXNG HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil || len(body) > 2<<20 || json.Unmarshal(body, &data) != nil {
		return data, response.StatusCode, true, fmt.Errorf("expected bounded SearXNG JSON response; enable JSON output")
	}
	return data, response.StatusCode, true, nil
}

// addResults turns one page of search hits into profiles. It reports how many
// were usable, how many were discarded because their URL was a cloaked link
// without a public host, and how many were unrelated or off-platform.
func (s *SearXNG) addResults(r *Result, q Query, data searchResponse, seen map[string]int, phraseStart, phraseCap int) (added, droppedHostless, droppedOther int) {
	for _, item := range data.Results {
		item.URL = recoverProfileURL(item.URL, item.Title, item.Content)
		u, err := cleanURL(item.URL)
		if err != nil {
			if cloakedURL(item.URL) {
				droppedHostless++
			} else {
				droppedOther++
			}
			continue
		}
		if !relevantSearchResult(q, item.URL, item.Title, item.Content) {
			droppedOther++
			continue
		}
		platform := platformFor(u.Hostname())
		if q.Platform == "all" && platform == "web" {
			droppedOther++
			continue
		}
		if q.Platform != "" && q.Platform != "all" && platform != q.Platform {
			droppedOther++
			continue
		}
		profile := indexedProfile(q, u.String(), data.RequestURL, item.Title, item.Content)
		if at, exists := seen[u.String()]; exists {
			mergeProfileFacts(&r.Profiles[at], profile)
			continue
		}
		if len(r.Profiles)-phraseStart >= phraseCap {
			break
		}
		seen[u.String()] = len(r.Profiles)
		r.Profiles = append(r.Profiles, profile)
		added++
	}
	return added, droppedHostless, droppedOther
}

func (s *SearXNG) Collect(ctx context.Context, q Query) Result {
	r := Result{Status: "FAILED", Incomplete: true}
	op := "searxng:" + q.Platform
	if q.Platform == "" {
		op = "searxng:web"
	}
	if q.Budget < 1 || q.Limit < 1 || q.Limit > 20 || !validIdentityQuery(q) {
		r.Events = append(r.Events, Event{op, "FAILED", "Name or username and valid limits required"})
		return r
	}
	suffix := ""
	if q.Platform != "" && q.Platform != "all" {
		found := false
		for _, platform := range Platforms() {
			if platform.Name == q.Platform {
				found = true
				suffix = " (site:" + strings.Join(platform.Domains, " OR site:") + ")"
			}
		}
		if !found {
			r.Events = append(r.Events, Event{op, "FAILED", "Unknown platform"})
			return r
		}
	}
	phrases := searchPhrases(q)
	if len(phrases) == 0 {
		r.Events = append(r.Events, Event{op, "FAILED", "Name or username and valid limits required"})
		return r
	}
	pages := s.opts.Pages
	if pages < 1 {
		pages = 1
	}
	phraseCap := q.Limit * 2
	if phraseCap < 6 {
		phraseCap = 6
	}
	seen := map[string]int{}
	parsedAny := false
	cloaked := 0
	upstreamUnavailable := false
	fallbackTried := map[string]bool{}
	retryPhrases := []string{}
	retryQueued := map[string]bool{}
	fetchOne := func(phrase string, page int) (searchResponse, bool) {
		data, statusCode, sent, err := s.fetch(ctx, phrase, page, suffix)
		if !sent {
			r.Events = append(r.Events, Event{op, "FAILED", "Invalid service URL"})
			return data, false
		}
		r.Requests++
		if err != nil {
			if statusCode == 0 {
				status, detail := networkFailure(err)
				r.Status = status
				r.Events = append(r.Events, Event{op, status, "SearXNG service unavailable: " + detail})
			} else {
				if statusCode == 401 || statusCode == 403 || statusCode == 429 {
					r.Status = "BLOCKED"
				}
				r.Events = append(r.Events, Event{op, r.Status, fmt.Sprintf("SearXNG HTTP %d; enable JSON output in search.formats, and check service access limits", statusCode)})
			}
			return data, false
		}
		return data, true
	}
phraseLoop:
	for index, phrase := range phrases {
		// Give every phrase its own collection allowance. A broad primary
		// phrase must not consume the whole cap before a company, location, or
		// organization variant has a chance to run.
		phraseStart := len(r.Profiles)
		for page := 1; page <= pages; page++ {
			// Once a phrase has lost an engine to a timeout, keep one budget
			// slot for the deferred retry: without it the phrases would consume
			// the whole budget and the retry below could never run.
			retryReserve := 0
			if len(retryPhrases) > 0 {
				retryReserve = 1
			}
			if ctx.Err() != nil || r.Requests+retryReserve >= q.Budget || len(r.Profiles)-phraseStart >= phraseCap {
				break
			}
			data, ok := fetchOne(phrase, page)
			if !ok {
				return r
			}
			retriedWithoutQuotes := false
			if page == 1 && len(data.Results) == 0 && len(data.Unresponsive) == 0 {
				// A quoted exact phrase can miss an index entry while the same
				// words unquoted match. Retry each phrase, not just the primary
				// one, so the company-and-role variant is not lost to quoting.
				if fallback := unquotePhrase(phrase); fallback != "" && fallback != phrase && r.Requests < q.Budget {
					fallbackTried[phrase] = true
					alternate, sent := fetchOne(fallback, 1)
					if !sent {
						return r
					}
					data = alternate
					retriedWithoutQuotes = true
				}
			}
			added, droppedHostless, droppedOther := s.addResults(&r, q, data, seen, phraseStart, phraseCap)
			cloaked += droppedHostless
			timedOut := upstreamTimedOut(data)
			// A phrase whose engine timed out is worth one more try, but only
			// after every other phrase has had its turn: retrying here would
			// spend the budget the company or site phrase needs. A suspension
			// ("too many requests") is not retried because it will not clear
			// before the next request.
			//
			// The retry matters even when another engine answered: the engine
			// that timed out may be the only one that lists the subject, so a
			// phrase answered by a different engine still needs it.
			if timedOut && !retryQueued[phrase] {
				retryPhrases = append(retryPhrases, phrase)
				retryQueued[phrase] = true
			}
			if added == 0 && len(data.Results) == 0 && len(data.Unresponsive) > 0 {
				upstreamUnavailable = true
				// SearXNG manages per-engine suspension. Do not block the healthy
				// local service because one upstream failed for this query.
				details := []string{}
				for _, raw := range data.Unresponsive {
					var pair []string
					if json.Unmarshal(raw, &pair) == nil && len(pair) >= 2 {
						detail := []rune(strings.Join(strings.Fields(pair[0]+": "+pair[1]), " "))
						details = append(details, string(detail[:min(180, len(detail))]))
					}
					if len(details) == 5 {
						break
					}
				}
				r.Events = append(r.Events, Event{op, "FAILED", fmt.Sprintf("Upstream engines unavailable for phrase %d/%d and no results returned; retry after the provider cooldown or repair the source configuration: %s", index+1, len(phrases), strings.Join(details, "; "))})
				// Without a company, location, or organization hint there is no
				// narrower variant worth retrying after a service-wide failure.
				if q.Company == "" && q.Location == "" && len(q.Organizations) == 0 {
					break phraseLoop
				}
				break
			}
			parsedAny = true
			detail := fmt.Sprintf("%d relevant links", added)
			if droppedHostless > 0 {
				detail += fmt.Sprintf("; %d discarded without a host (engine URL cloaking)", droppedHostless)
			}
			if droppedOther > 0 {
				detail += fmt.Sprintf("; %d outside the query or platform", droppedOther)
			}
			if retriedWithoutQuotes {
				detail += "; matched the words without exact quotes"
			}
			if len(data.Unresponsive) > 0 {
				detail += fmt.Sprintf("; %d upstream engines unavailable (phrase %d/%d, page %d)", len(data.Unresponsive), index+1, len(phrases), page)
			}
			detail += ". No matches do not establish account absence."
			r.Events = append(r.Events, Event{op, "SUCCESS", detail})
		}
	}
	// A timeout is transient: SearXNG suspends an engine per query, not for
	// the whole session, so the same phrase often answers on the next request.
	// Retry each timed-out phrase once, now that every other phrase has had its
	// turn, while budget and time remain. The retry runs even when another
	// engine already answered with unrelated namesakes: the timed-out engine
	// may be the only one that lists the subject, so generic profiles must not
	// mask it.
	for _, phrase := range retryPhrases {
		if ctx.Err() != nil || r.Requests >= q.Budget {
			break
		}
		phraseStart := len(r.Profiles)
		data, ok := fetchOne(phrase, 1)
		if !ok {
			return r
		}
		added, droppedHostless, droppedOther := s.addResults(&r, q, data, seen, phraseStart, phraseCap)
		cloaked += droppedHostless
		if added == 0 && len(data.Results) == 0 && len(data.Unresponsive) > 0 {
			continue
		}
		parsedAny = true
		detail := fmt.Sprintf("%d relevant links", added)
		if droppedHostless > 0 {
			detail += fmt.Sprintf("; %d discarded without a host (engine URL cloaking)", droppedHostless)
		}
		if droppedOther > 0 {
			detail += fmt.Sprintf("; %d outside the query or platform", droppedOther)
		}
		r.Events = append(r.Events, Event{op, "SUCCESS", "Retried a phrase after a transient upstream timeout: " + detail})
	}
	// A quoted exact phrase can return an empty page while the words themselves
	// are indexed. Retry the primary phrase unquoted before declaring the
	// subject absent, but do not spend a request after an upstream failure.
	if len(r.Profiles) == 0 && !upstreamUnavailable && r.Requests < q.Budget && !fallbackTried[phrases[0]] {
		if fallback := unquotePhrase(phrases[0]); fallback != "" && fallback != phrases[0] {
			data, ok := fetchOne(fallback, 1)
			if !ok {
				return r
			}
			parsedAny = true
			added, droppedHostless, droppedOther := s.addResults(&r, q, data, seen, 0, phraseCap)
			cloaked += droppedHostless
			if added > 0 {
				detail := fmt.Sprintf("%d relevant links", added)
				if droppedHostless > 0 {
					detail += fmt.Sprintf("; %d discarded without a host (engine URL cloaking)", droppedHostless)
				}
				if droppedOther > 0 {
					detail += fmt.Sprintf("; %d outside the query or platform", droppedOther)
				}
				r.Events = append(r.Events, Event{op, "SUCCESS", "Fallback search for the exact phrase without quotes: " + detail})
			}
		}
	}
	rankResults(r.Profiles, q)
	r.Profiles = r.Profiles[:min(q.Limit, len(r.Profiles))]
	switch {
	case len(r.Profiles) > 0:
		r.Status = "SUCCESS"
	case cloaked > 0:
		r.Status = "FAILED"
		r.Events = append(r.Events, Event{op, "FAILED", fmt.Sprintf("%d result(s) were discarded because the upstream engine returned URLs without a host (URL cloaking) and no destination could be opened. Configure an engine that returns destination URLs.", cloaked)})
	case parsedAny:
		r.Status = "EMPTY"
	}
	return r
}

func NewConfiguredDiscovery(timeout time.Duration, endpoint string) (*Discovery, error) {
	return NewConfiguredDiscoveryWithOptions(timeout, endpoint, SearXNGOptions{})
}

func NewConfiguredDiscoveryWithOptions(timeout time.Duration, endpoint string, opts SearXNGOptions) (*Discovery, error) {
	d := NewDiscovery(timeout)
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8888"
	}
	s, err := NewSearXNGWithOptions(endpoint, timeout, opts)
	if err != nil {
		return nil, err
	}
	d.providers[0] = s
	return d, nil
}
