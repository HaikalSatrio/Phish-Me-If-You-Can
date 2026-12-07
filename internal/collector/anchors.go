package collector

import (
	"context"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

type discoveryAnchor struct {
	DiscoverAccounts        bool
	URL, Platform, Username string
	Name                    string
	Derived                 bool
	InstagramPosts          int
	InstagramAfter          map[string]string
	SocialPosts             int
	GitHubCommits           bool
}

func discoveryQueries(q Query) []Query {
	out := primaryDiscoveryQueries(q)
	seen := map[string]bool{strings.ToLower(q.Name): true}
	for _, name := range q.Names {
		if seen[strings.ToLower(name)] || !plausiblePersonName(name) {
			continue
		}
		seen[strings.ToLower(name)] = true
		next := q
		next.Name, next.Username, next.Platform, next.Accounts, next.Names, next.URLs = name, "", "", nil, nil, nil
		out = append(out, next)
	}
	for _, raw := range q.Emails {
		email, err := domain.NormalizeEmailClue(raw)
		if err != nil || email == "" || seen[email] {
			continue
		}
		seen[email] = true
		next := q
		next.Name, next.Username, next.Platform, next.Email = "", "", "", email
		next.Accounts, next.Names, next.Emails = nil, nil, nil
		out = append(out, next)
	}
	return out
}

func primaryDiscoveryQueries(q Query) []Query {
	if q.Focused {
		seen := map[string]bool{}
		for _, a := range q.Accounts {
			seen[a.Platform+":"+strings.ToLower(a.Username)] = true
		}
		accounts := append([]domain.AccountClue(nil), q.Accounts...)
		for _, raw := range q.URLs {
			if platform, handle, ok := AccountRoute(raw); ok && !seen[platform+":"+strings.ToLower(handle)] {
				accounts = append(accounts, domain.AccountClue{Platform: platform, Username: handle})
				seen[platform+":"+strings.ToLower(handle)] = true
			}
		}
		q.Accounts = accounts
	}
	if len(q.Accounts) == 0 {
		if q.Name == "" && q.Username == "" && q.Email == "" {
			return nil
		}
		return []Query{q}
	}
	out := []Query{}
	for _, account := range q.Accounts {
		next := q
		next.Platform, next.Username = account.Platform, account.Username
		next.Accounts, next.URL = nil, ""
		out = append(out, next)
	}
	if strings.TrimSpace(q.Name) != "" {
		next := q
		next.Platform, next.Username, next.Accounts, next.URL = "", "", nil, ""
		out = append(out, next)
	}
	return out
}

func discoveryAnchors(q Query) []discoveryAnchor {
	out := []discoveryAnchor{}
	if q.URL != "" {
		out = append(out, discoveryAnchor{URL: q.URL, Platform: q.Platform})
	}
	for _, raw := range q.URLs {
		if raw != q.URL {
			out = append(out, discoveryAnchor{URL: raw})
		}
	}
	for _, query := range discoveryQueries(q) {
		if query.Username == "" || query.Platform == "" || query.Platform == "all" {
			continue
		}
		if raw, err := accountURL(query.Platform, query.Username); err == nil {
			out = append(out, discoveryAnchor{URL: raw, Platform: query.Platform, Username: query.Username, Derived: true})
		}
	}
	return out
}

func discoveryURLKey(raw string) string {
	u, err := cleanURL(raw)
	if err != nil {
		return raw
	}
	if platformFor(u.Hostname()) != "web" {
		u.Host = strings.TrimPrefix(u.Host, "www.")
		u.Path = strings.TrimSuffix(u.Path, "/")
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) == 2 {
			tab := strings.ToLower(parts[1])
			platform := platformFor(u.Hostname())
			reserved := strings.Contains(" p reel reels explore accounts i search ", " "+strings.ToLower(parts[0])+" ")
			if !reserved && (platform == "instagram" && (tab == "reels" || tab == "feed" || tab == "tagged") || platform == "x" && (tab == "media" || tab == "with_replies")) {
				u.Path = "/" + parts[0]
			}
		}
		query := u.Query()
		for key := range query {
			if strings.HasPrefix(strings.ToLower(key), "utm_") || key == "hl" || key == "igsh" || key == "igshid" || key == "fbclid" {
				query.Del(key)
			}
		}
		u.RawQuery = query.Encode()
	}
	return u.String()
}

func mergeProfileFacts(dst *Profile, src Profile) {
	if dst.FactSources == nil {
		dst.FactSources = map[string]FactSource{}
	}
	if dst.Login == "" && src.Login != "" {
		dst.Login = src.Login
		dst.FactSources["username"] = SourceForFact(src, Fact{Type: "username", Value: src.Login})
	}
	if dst.Name == "" && src.Name != "" {
		dst.Name = src.Name
		dst.FactSources["name"] = SourceForFact(src, Fact{Type: "name", Value: src.Name})
	}
	for _, field := range []struct {
		kind  string
		dst   *string
		value string
	}{
		{"workplace", &dst.Company, src.Company},
		{"location", &dst.Location, src.Location},
		{"email", &dst.Email, src.Email},
		{"website", &dst.Blog, src.Blog},
	} {
		if *field.dst != "" {
			fact := Fact{Type: field.kind, Value: *field.dst}
			dst.FactSources[field.kind+"\x00"+fact.Value] = SourceForFact(*dst, fact)
		}
		if strings.TrimSpace(field.value) == "" {
			continue
		}
		fact := Fact{Type: field.kind, Value: field.value}
		source := SourceForFact(src, fact)
		if *field.dst == "" {
			*field.dst = field.value
			dst.FactSources[field.kind] = source
			dst.FactSources[field.kind+"\x00"+field.value] = source
		} else if *field.dst != field.value {
			src.Facts = append(append([]Fact(nil), src.Facts...), fact)
		}
	}
	seen := map[Fact]bool{}
	counts := map[string]int{}
	for _, fact := range dst.Facts {
		seen[fact] = true
		counts[fact.Type]++
		dst.FactSources[fact.Type+"\x00"+fact.Value] = SourceForFact(*dst, fact)
	}
	for _, fact := range src.Facts {
		cap := 8
		if fact.Type == "instagram_post" {
			cap = 12
		}
		if seen[fact] || counts[fact.Type] >= cap {
			continue
		}
		seen[fact] = true
		counts[fact.Type]++
		dst.Facts = append(dst.Facts, fact)
		source := SourceForFact(src, fact)
		dst.FactSources[fact.Type+"\x00"+fact.Value] = source
		if counts[fact.Type] == 1 {
			dst.FactSources[fact.Type] = source
		}
	}
	for _, field := range []struct {
		kind  string
		value *string
	}{
		{"workplace", &dst.Company}, {"location", &dst.Location},
		{"email", &dst.Email}, {"website", &dst.Blog},
	} {
		values := map[string]bool{}
		if *field.value != "" {
			values[*field.value] = true
		}
		for _, fact := range dst.Facts {
			if fact.Type == field.kind && strings.TrimSpace(fact.Value) != "" {
				values[fact.Value] = true
			}
		}
		if len(values) <= 1 {
			continue
		}
		if *field.value != "" {
			fact := Fact{Type: field.kind, Value: *field.value}
			if !seen[fact] {
				dst.Facts = append(dst.Facts, fact)
				dst.FactSources[field.kind+"\x00"+fact.Value] = SourceForFact(*dst, fact)
			}
		}
		*field.value = ""
	}
}

// SourceForFact keeps query-specific provenance for distinct values of a field.
func SourceForFact(p Profile, fact Fact) FactSource {
	if source, ok := p.FactSources[fact.Type+"\x00"+fact.Value]; ok {
		return source
	}
	if source, ok := p.FactSources[fact.Type]; ok {
		return source
	}
	return FactSource{URL: p.SourceURL, ResponseSHA256: p.ResponseSHA256, Rule: p.Rule}
}

func (d *Discovery) collectAnchor(ctx context.Context, anchor discoveryAnchor, budget int) Result {
	r := Result{Status: "FAILED"}
	op := "web:anchor"
	if anchor.Platform != "" {
		op += ":" + anchor.Platform
	}
	u, err := cleanURL(anchor.URL)
	if err != nil || anchor.Platform != "" && anchor.Platform != "all" && platformFor(u.Hostname()) != anchor.Platform {
		r.Status = "BLOCKED"
		r.Events = []Event{{op, r.Status, "Invalid public URL or URL outside the requested platform"}}
		return r
	}
	r = d.page.Collect(ctx, Query{URL: anchor.URL, Name: anchor.Name, Budget: budget, Limit: 1, DiscoverAccounts: anchor.DiscoverAccounts, InstagramPosts: anchor.InstagramPosts, InstagramAfter: anchor.InstagramAfter, SocialPosts: anchor.SocialPosts, GitHubCommits: anchor.GitHubCommits})
	detail := "Public page could not be collected"
	if len(r.Events) > 0 {
		detail = r.Events[len(r.Events)-1].Detail
	}
	if r.Status == "SUCCESS" && len(r.Profiles) > 0 {
		p := r.Profiles[0]
		final, finalErr := cleanURL(p.URL)
		match := finalErr == nil
		if match && anchor.Platform != "" && anchor.Platform != "all" {
			match = platformFor(final.Hostname()) == anchor.Platform
		}
		if match && anchor.Derived {
			match = strings.EqualFold(strings.Trim(final.Path, "/"), strings.Trim(u.Path, "/"))
			metadata := ""
			for _, f := range p.Facts {
				if f.Type == "page_title" || f.Type == "page_description" {
					metadata += " " + f.Value
				}
				if f.Type == "page_title" {
					for _, unavailable := range []string{"page not found", "profile not found", "user not found", "account not found", "account suspended", "account doesn't exist", "page isn't available"} {
						if strings.Contains(strings.ToLower(f.Value), unavailable) {
							match = false
						}
					}
				}
			}
			match = match && relevantResult(Query{Username: anchor.Username}, metadata)
		}
		if match {
			p.Key = keyFor("web", p.URL)
			r.Profiles = []Profile{p}
			detail = "Public page retained as a candidate; account ownership and employment remain unverified"
		} else {
			r.Status, r.Profiles = "EMPTY", nil
			detail = "Page metadata did not identify the supplied handle, or the destination changed; this does not establish account absence"
		}
	} else {
		r.Profiles = nil
		if r.Status == "SUCCESS" {
			r.Status = "EMPTY"
		}
	}
	r.Events = append(r.Events, Event{op, r.Status, detail})
	return r
}
