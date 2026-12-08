package collector

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// clearanceJar is a cookie jar that survives between runs.
//
// A CAPTCHA or interstitial is cleared once, by a browser that actually
// executed the challenge, and the clearance is a cookie (cf_clearance,
// __cf_bm, a session id). Keeping that cookie on disk means the next run
// reaches the page over plain HTTP without a browser at all, which is the
// only way a solve pays for itself instead of costing a browser launch per
// request.
//
// The jar stores host scheduling data only, in the same state directory as
// the access cooldowns, and never logs a cookie value.
type clearanceJar struct {
	dir    string
	mu     sync.Mutex
	loaded map[string]bool
	hosts  map[string][]storedCookie
}

// ClearanceJar is the exported handle the search package carries through a run.
type ClearanceJar = clearanceJar

// NewClearanceJar returns a persistent cookie jar rooted at dir.
func NewClearanceJar(dir string) *ClearanceJar { return newClearanceJar(dir) }

type storedCookie struct {
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Expires  int64  `json:"expires,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"http_only,omitempty"`
}

func newClearanceJar(dir string) *clearanceJar {
	return &clearanceJar{dir: dir, loaded: map[string]bool{}, hosts: map[string][]storedCookie{}}
}

// bucket keys one stored file per registrable host so a jar read never has to
// parse the whole state directory.
func bucket(host string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(host))))
}

func (j *clearanceJar) path(host string) string {
	return filepath.Join(j.dir, "cookies", bucket(host)+".json")
}

// load reads one host bucket from disk once. A corrupt or oversized file is
// ignored rather than failing the run: a stale jar must never block collection.
func (j *clearanceJar) load(host string) {
	host = strings.ToLower(host)
	if j.loaded[host] {
		return
	}
	j.loaded[host] = true
	body, err := os.ReadFile(j.path(host))
	if err != nil || len(body) > 1<<20 {
		return
	}
	var list []storedCookie
	if json.Unmarshal(body, &list) != nil {
		return
	}
	j.hosts[host] = append(j.hosts[host], list...)
}

func (j *clearanceJar) save(host string) {
	list := j.hosts[strings.ToLower(host)]
	if len(list) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(j.path(host)), 0700); err != nil {
		return
	}
	body, err := json.Marshal(list)
	if err != nil {
		return
	}
	tmp := j.path(host) + ".tmp"
	if os.WriteFile(tmp, body, 0600) == nil {
		os.Rename(tmp, j.path(host))
	}
}

// SetCookies implements http.CookieJar.
func (j *clearanceJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	if u == nil || len(cookies) == 0 {
		return
	}
	host := strings.ToLower(u.Hostname())
	j.mu.Lock()
	defer j.mu.Unlock()
	j.load(host)
	j.merge(host, cookies)
	j.save(host)
}

// merge folds cookies into the host bucket, replacing an entry with the same
// domain, path and name and dropping entries the browser just expired.
func (j *clearanceJar) merge(host string, cookies []*http.Cookie) {
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		domain := strings.ToLower(strings.TrimPrefix(c.Domain, "."))
		if domain == "" {
			domain = host
		}
		path := c.Path
		if path == "" {
			path = "/"
		}
		list := j.hosts[host]
		replaced := false
		kept := list[:0]
		for _, s := range list {
			if s.Domain == domain && s.Path == path && s.Name == c.Name {
				replaced = true
				if c.MaxAge < 0 || !c.Expires.IsZero() && c.Expires.Before(time.Now()) {
					continue // an explicit delete removes the entry
				}
				s.Value, s.Secure, s.HTTPOnly = c.Value, c.Secure, c.HttpOnly
				if !c.Expires.IsZero() {
					s.Expires = c.Expires.Unix()
				}
				kept = append(kept, s)
				continue
			}
			kept = append(kept, s)
		}
		list = kept
		if !replaced && c.MaxAge >= 0 && (c.Expires.IsZero() || c.Expires.After(time.Now())) {
			entry := storedCookie{Domain: domain, Path: path, Name: c.Name, Value: c.Value, Secure: c.Secure, HTTPOnly: c.HttpOnly}
			if !c.Expires.IsZero() {
				entry.Expires = c.Expires.Unix()
			}
			list = append(list, entry)
		}
		j.hosts[host] = list
	}
}

// Cookies implements http.CookieJar.
func (j *clearanceJar) Cookies(u *url.URL) []*http.Cookie {
	if u == nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	j.mu.Lock()
	defer j.mu.Unlock()
	// A clearance cookie is often set on the registrable domain, so a request
	// to a subdomain must read the parent buckets too.
	for _, name := range ancestors(host) {
		j.load(name)
	}
	now := time.Now().Unix()
	out := []*http.Cookie{}
	secure := u.Scheme == "https"
	for _, name := range ancestors(host) {
		for _, s := range j.hosts[name] {
			if s.Expires > 0 && s.Expires < now {
				continue
			}
			if s.Secure && !secure {
				continue
			}
			if !domainMatches(host, s.Domain) || !pathMatches(u.Path, s.Path) {
				continue
			}
			c := &http.Cookie{Name: s.Name, Value: s.Value, Domain: s.Domain, Path: s.Path, Secure: s.Secure, HttpOnly: s.HTTPOnly}
			if s.Expires > 0 {
				c.Expires = time.Unix(s.Expires, 0)
			}
			out = append(out, c)
		}
	}
	sort.Slice(out, func(a, b int) bool { return len(out[a].Path) > len(out[b].Path) })
	return out
}

// ancestors lists a host and each of its parent labels, so a cookie stored on
// a registrable domain is visible to every subdomain request.
func ancestors(host string) []string {
	host = strings.ToLower(host)
	if host == "" {
		return nil
	}
	out := []string{host}
	for {
		i := strings.IndexByte(host, '.')
		if i < 0 {
			break
		}
		host = host[i+1:]
		out = append(out, host)
	}
	return out
}

// adopt copies every cookie the browser captured into the jar bucket of each
// cookie's own domain, so a clearance set on a parent domain is reused for
// later requests to any host it covers.
func (j *clearanceJar) adopt(cookies []*http.Cookie, at *url.URL) {
	byDomain := map[string][]*http.Cookie{}
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		domain := strings.ToLower(strings.TrimPrefix(c.Domain, "."))
		if domain == "" && at != nil {
			domain = strings.ToLower(at.Hostname())
		}
		if domain == "" {
			continue
		}
		byDomain[domain] = append(byDomain[domain], c)
	}
	for domain, list := range byDomain {
		j.mu.Lock()
		j.load(domain)
		j.merge(domain, list)
		j.save(domain)
		j.mu.Unlock()
	}
}

func domainMatches(host, domain string) bool {
	host, domain = strings.ToLower(host), strings.ToLower(domain)
	if domain == "" {
		return true
	}
	return host == domain || strings.HasSuffix(host, "."+domain)
}

func pathMatches(request, stored string) bool {
	if stored == "" || stored == "/" {
		return true
	}
	if !strings.HasPrefix(request, stored) {
		return false
	}
	return len(request) == len(stored) || stored[len(stored)-1] == '/' || request[len(stored)] == '/'
}

// hasClearance reports whether the jar holds any unexpired cookie for host.
// It is used to decide whether a plain retry is worth one request before
// spending a browser launch.
func (j *clearanceJar) hasClearance(host string) bool {
	if j == nil {
		return false
	}
	u := &url.URL{Scheme: "https", Host: host, Path: "/"}
	return len(j.Cookies(u)) > 0
}
