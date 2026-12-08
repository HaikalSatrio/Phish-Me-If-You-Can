package collector

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var errNonPublicDNS = errors.New("non-public DNS destination")

type dialResult struct {
	conn net.Conn
	err  error
}

// Race already validated addresses so an unreachable IPv6 route cannot consume the whole request timeout.
func dialCheckedIPs(ctx context.Context, network, port string, ips []netip.Addr, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if len(ips) == 0 {
		return nil, &net.DNSError{Err: "no addresses returned", IsNotFound: true}
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, errNonPublicDNS
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan dialResult)
	for i, ip := range ips {
		go func(delay time.Duration, address string) {
			if delay > 0 {
				timer := time.NewTimer(delay)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
			}
			conn, err := dial(ctx, network, address)
			select {
			case results <- dialResult{conn, err}:
			case <-ctx.Done():
				if conn != nil {
					conn.Close()
				}
			}
		}(time.Duration(i)*250*time.Millisecond, net.JoinHostPort(ip.String(), port))
	}
	var lastErr error
	for range ips {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case result := <-results:
			if result.err == nil {
				return result.conn, nil
			}
			lastErr = result.err
		}
	}
	return nil, fmt.Errorf("public destination unreachable: %w", lastErr)
}

func networkFailure(err error) (string, string) {
	var dnsError *net.DNSError
	var certificateError *tls.CertificateVerificationError
	var networkError net.Error
	var operationError *net.OpError
	var deferred *accessError
	switch {
	case errors.As(err, &deferred):
		return "BLOCKED", deferred.Error()
	case errors.Is(err, errNonPublicDNS):
		return "BLOCKED", "DNS returned a non-public address; destination was not fetched"
	case errors.Is(err, context.Canceled):
		return "FAILED", "Request cancelled"
	case errors.As(err, &dnsError):
		return "FAILED", "DNS lookup failed; check the network resolver"
	case errors.As(err, &certificateError):
		return "FAILED", "TLS certificate verification failed"
	case errors.As(err, &networkError) && networkError.Timeout():
		return "FAILED", "Request timed out"
	case errors.As(err, &operationError):
		return "FAILED", "Connection failed after DNS resolution; check network access to the source"
	default:
		return "FAILED", "Network request failed"
	}
}

func publicIP(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "64:ff9b::/96", "2002::/16"} {
		if netip.MustParsePrefix(s).Contains(a) {
			return false
		}
	}
	return true
}

// publicHostname reports whether a URL host names a public destination. A
// search engine that cloaks result links can return either an empty host
// ("http:///go/v1/...") or a bare first path segment as the host
// ("http://go/v1/..."). Neither can be fetched, so a host without a dot is
// not a public hostname.
func publicHostname(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return publicIP(a)
	}
	return strings.Contains(host, ".")
}

// cloakedURL reports whether raw looks like a search engine's redirect
// envelope rather than a destination: a hostless HTTP(S) link whose path is
// a tracking prefix such as /go/v1/. Brave adopted this after 2026-11-11 and
// the destination is encrypted, so the link cannot be resolved server side.
func cloakedURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if u.Hostname() == "" {
		return true
	}
	return !publicHostname(u.Hostname()) && !strings.Contains(u.Hostname(), ":")
}

func cleanURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || (u.Port() != "" && u.Port() != "443" && u.Port() != "80") {
		return nil, fmt.Errorf("only public HTTP(S) URLs on standard ports are supported")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return nil, fmt.Errorf("local URLs are not supported")
	}
	if !publicHostname(host) {
		return nil, fmt.Errorf("URL has no public host")
	}
	u.Fragment = ""
	return u, nil
}

func publicClient(timeout time.Duration) *http.Client {
	return publicClientWithJar(timeout, nil)
}

// publicClientWithJar returns the standard collecting client, optionally
// sharing a persistent cookie jar so a clearance obtained once is reused by
// later plain-HTTP requests.
func publicClientWithJar(timeout time.Duration, jar *clearanceJar) *http.Client {
	transport := &http.Transport{Proxy: nil, MaxIdleConns: 10, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: timeout, ResponseHeaderTimeout: timeout}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := lookupPublicIPs(ctx, host)
		if err != nil {
			return nil, err
		}
		return dialCheckedIPs(ctx, network, port, ips, (&net.Dialer{Timeout: timeout}).DialContext)
	}
	client := &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	if jar != nil {
		client.Jar = jar
	}
	return client
}

func readPublic(ctx context.Context, client *http.Client, raw string, headers map[string]string) ([]byte, string, string, string) {
	body, status, detail, content, _ := readPublicOnce(ctx, client, raw, headers)
	return body, status, detail, content
}

func readPublicOnce(ctx context.Context, client *http.Client, raw string, headers map[string]string) ([]byte, string, string, string, string) {
	body, status, detail, content, location, kind := readPublicPlain(ctx, client, raw, headers)
	if status != "BLOCKED" {
		return body, status, detail, content, location
	}
	// A challenge page is worth a solve only when a solver is configured and
	// the barrier is one a browser can clear. A login wall or a bare 403 has
	// nothing to solve, so the collector keeps its previous answer.
	solver := solverFrom(ctx)
	if !solver.Enabled() || kind == challengeNone || kind == challengeLogin {
		return body, status, detail, content, location
	}
	jar := jarFrom(ctx)
	solved, _ := solver.solveOnce(ctx, raw, jar)
	if !solved.OK {
		if solved.Detail != "" {
			return nil, status, detail + "; " + solved.Detail, content, location
		}
		return body, status, detail, content, location
	}
	// A solved page is real content now; report it as a successful read that
	// was rendered in a browser, so the report says where the HTML came from.
	return []byte(solved.HTML), "SUCCESS", "Challenge cleared in a local browser; clearance cookies stored for later requests", "text/html", ""
}

// readPublicPlain is the previous plain-HTTP read, unchanged except that it
// also reports which barrier it hit so the caller can decide to solve it.
func readPublicPlain(ctx context.Context, client *http.Client, raw string, headers map[string]string) ([]byte, string, string, string, string, string) {
	if _, err := cleanURL(raw); err != nil {
		return nil, "BLOCKED", "URL is not an allowed public destination", "", "", challengeNone
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "FAILED", "Invalid request", "", "", challengeNone
	}
	req.Header.Set("User-Agent", "PMIYC/0.3 public-exposure-research")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	// Attach the persistent clearance jar at request time rather than at
	// collector construction: the jar arrives through the run context, and
	// every collector here shares one client per source.
	if jar := jarFrom(ctx); jar != nil && client.Jar == nil {
		clone := *client
		clone.Jar = jar
		client = &clone
	}
	resp, err := doAccess(client, req)
	if err != nil {
		status, detail := networkFailure(err)
		return nil, status, detail, "", "", challengeNone
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, "EMPTY", "Public resource not found", "", "", challengeNone
	}
	if resp.StatusCode == 301 || resp.StatusCode == 302 || resp.StatusCode == 303 || resp.StatusCode == 307 || resp.StatusCode == 308 {
		return nil, "BLOCKED", fmt.Sprintf("HTTP %d redirect", resp.StatusCode), "", resp.Header.Get("Location"), challengeNone
	}
	if resp.StatusCode == 429 {
		return nil, "BLOCKED", "HTTP 429 rate limit; retry later", "", "", challengeNone
	}
	if resp.StatusCode == 401 {
		return nil, "BLOCKED", "HTTP 401 authentication required", "", "", challengeLogin
	}
	if resp.StatusCode == 999 {
		return nil, "BLOCKED", "HTTP 999 access restriction (bot detection); retry later", "", "", challengeNone
	}
	if resp.StatusCode == 403 || resp.StatusCode == 503 {
		// A refusal may still carry a solvable challenge body, so read it
		// before deciding. Anything else at this status is a hard denial.
		b, _ := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
		if kind := detectChallenge(resp.StatusCode, b); kind != challengeNone {
			return nil, "BLOCKED", describeChallenge(kind), "", "", kind
		}
		return nil, "BLOCKED", fmt.Sprintf("HTTP %d; access restriction or redirect not followed", resp.StatusCode), "", "", challengeNone
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, "BLOCKED", fmt.Sprintf("HTTP %d; access restriction or redirect not followed", resp.StatusCode), "", "", challengeNone
	}
	if resp.StatusCode != 200 {
		return nil, "FAILED", fmt.Sprintf("HTTP %d", resp.StatusCode), "", "", challengeNone
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(b) > 2<<20 {
		return nil, "FAILED", "Unreadable or oversized response", "", "", challengeNone
	}
	// A 200 with a challenge body is still a challenge, not real content.
	if kind := detectChallenge(resp.StatusCode, b); kind != challengeNone {
		return nil, "BLOCKED", describeChallenge(kind), "", "", kind
	}
	return b, "SUCCESS", "Public response retrieved", resp.Header.Get("Content-Type"), "", challengeNone
}

type publicResponse struct {
	Body                         []byte
	URL, Status, Detail, Content string
	Requests                     int
}

// Each redirect is validated before fetching and consumes the caller's budget.
func fetchPublic(ctx context.Context, client *http.Client, raw string, budget int, allowRedirect func(*url.URL) bool) publicResponse {
	r := publicResponse{URL: raw, Status: "FAILED", Detail: "Request budget exhausted"}
	visited := map[string]bool{}
	for r.Requests < budget && r.Requests < 5 {
		if ctx.Err() != nil {
			r.Detail = "Request cancelled or session timed out"
			return r
		}
		u, err := cleanURL(r.URL)
		if err != nil {
			r.Status, r.Detail = "BLOCKED", "URL is not an allowed public destination"
			return r
		}
		visited[u.String()] = true
		var location string
		r.Body, r.Status, r.Detail, r.Content, location = readPublicOnce(ctx, client, u.String(), nil)
		r.Requests++
		if location == "" {
			return r
		}
		next, err := url.Parse(location)
		if err != nil {
			r.Status, r.Detail = "FAILED", "Invalid redirect URL"
			return r
		}
		next, err = cleanURL(u.ResolveReference(next).String())
		if err != nil || (u.Scheme == "https" && next.Scheme != "https") || (allowRedirect != nil && !allowRedirect(next)) {
			r.Status, r.Detail = "BLOCKED", "Redirect destination is outside the allowed public scope"
			return r
		}
		if visited[next.String()] {
			r.Status, r.Detail = "FAILED", "Redirect loop detected"
			return r
		}
		r.URL = next.String()
	}
	r.Status, r.Detail = "FAILED", "Redirect limit or request budget reached"
	return r
}
