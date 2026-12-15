package collector

import (
	"context"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/personname"
)

// observedHandle is a platform handle carried by the URL of a page that states
// the subject's name. It is a clue, not a verification: accounts found through
// it still need the same review as any other candidate.
type observedHandle struct {
	handle string
	from   string
}

// observedHandles lists the handles a name search can follow. A plain name
// search meets the subject's own pages only by name; the handle their URL
// carries is what lets the search ask where that handle publishes profiles
// elsewhere, instead of stopping at the namesakes the index lists.
func observedHandles(q Query, profiles []Profile, limit int) []observedHandle {
	if limit < 1 || strings.TrimSpace(q.Name) == "" {
		return nil
	}
	out := []observedHandle{}
	seen := map[string]bool{}
	collect := func(generatedOnly bool) {
		for _, p := range profiles {
			if len(out) >= limit {
				return
			}
			if !pageStatesName(q.Name, p) {
				continue
			}
			_, handle, ok := AccountRoute(p.URL)
			if !ok || len(handle) < 3 || len(handle) > 40 {
				continue
			}
			// A slug with a long numeric tail is a generated profile ID, not a
			// handle the subject chose; a chosen handle is the better lead.
			if generatedHandleSuffix(handle) != generatedOnly {
				continue
			}
			key := strings.ToLower(handle)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, observedHandle{handle: handle, from: p.URL})
		}
	}
	collect(false)
	collect(true)
	return out
}

// generatedHandleSuffix reports a handle that ends in a generated profile ID,
// such as the "a42551283" tail LinkedIn appends to an unnamed slug.
func generatedHandleSuffix(handle string) bool {
	tail := handle
	if i := strings.LastIndexAny(handle, "-_"); i >= 0 {
		tail = handle[i+1:]
	}
	if len(tail) < 6 {
		return false
	}
	digits := 0
	for _, r := range tail {
		if r < '0' || r > '9' {
			digits = 0
			continue
		}
		digits++
	}
	return digits >= 6
}

// pageStatesName reports whether a page's own text names the subject. The
// profile body and description are the strongest sign; an indexed title that
// repeats the whole name is enough to follow its handle, because the account
// found this way is still only a candidate.
func pageStatesName(name string, p Profile) bool {
	if hasPublicName(name, p) {
		return true
	}
	words := searchWords(name)
	if words == "" {
		return false
	}
	needle := " " + words + " "
	for _, f := range p.Facts {
		if f.Type != "search_title" && f.Type != "page_title" {
			continue
		}
		if strings.Contains(" "+searchWords(f.Value)+" ", needle) && !personname.ExcludedContext(f.Value) {
			return true
		}
	}
	return false
}

// searchObservedHandles asks the index where a handle seen on the subject's own
// page publishes profiles, then inspects what it finds. A platform profile
// reached this way is not lost behind the namesakes that fill the index. One
// review slot is kept for accounts those profiles publish in turn.
func (d *Discovery) searchObservedHandles(ctx context.Context, q Query, r *Result, attempted map[string]bool, seen map[string]int) {
	room := q.Limit - 1
	if room < 1 {
		return
	}
	for _, observed := range observedHandles(q, r.Profiles, 2) {
		if ctx.Err() != nil || len(r.Profiles) >= room || q.Budget-r.Requests < 3 {
			return
		}
		for _, provider := range d.providers {
			if ctx.Err() != nil || len(r.Profiles) >= room || q.Budget-r.Requests < 3 {
				return
			}
			query := Query{Name: q.Name, Username: observed.handle, Email: q.Email, Organizations: q.Organizations, Company: q.Company, Location: q.Location, Budget: 1, Limit: min(2, room-len(r.Profiles))}
			part := provider.Collect(ctx, query)
			r.Requests += part.Requests
			r.Events = append(r.Events, researchEvents(part.Events)...)
			r.Research = append(r.Research, domain.ResearchStep{Action: "search_handle", FromURL: observed.from, Query: observed.handle, Reason: "check where the handle on the subject's own page publishes profiles; ownership unverified", Status: part.Status, Requests: part.Requests})
			added := false
			for _, p := range part.Profiles {
				if len(r.Profiles) >= room {
					break
				}
				if _, err := cleanURL(p.URL); err != nil {
					continue
				}
				key := discoveryURLKey(p.URL)
				if _, exists := seen[key]; exists {
					continue
				}
				p.Key = keyFor("web", p.URL)
				p.DiscoveryBasis, p.LinkedFrom = "handle on a page that states the subject's name; ownership unverified", observed.from
				if !attempted[key] && r.Requests < q.Budget && ctx.Err() == nil {
					attempted[key] = true
					page := d.page.Collect(ctx, Query{URL: p.URL, Limit: 1, Budget: d.inspectionBudget(p.URL, q.Budget-r.Requests, 2), DiscoverAccounts: q.DiscoverAccounts})
					r.Requests += page.Requests
					r.Access = append(r.Access, page.Access...)
					for _, event := range page.Events {
						if strings.HasPrefix(event.Operation, "instagram:") || strings.HasPrefix(event.Operation, "social:") {
							r.Events = append(r.Events, event)
						}
					}
					r.Research = append(r.Research, domain.ResearchStep{Action: "inspect_result", FromURL: observed.from, URL: p.URL, Query: observed.handle, Reason: "inspect destination evidence; a handle match alone does not link identities", Status: page.Status, Requests: page.Requests})
					for _, got := range page.Profiles {
						attempted[discoveryURLKey(got.URL)] = true
						mergeProfileFacts(&p, got)
					}
				}
				seen[key] = len(r.Profiles)
				r.Profiles = append(r.Profiles, p)
				added = true
			}
			if added {
				break
			}
		}
	}
}
