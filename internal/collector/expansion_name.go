package collector

import (
	"context"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/profile"
)

// maxExpandedNames bounds how many fuller names one short-keyword search may
// follow, so a common given name cannot multiply the query budget.
const maxExpandedNames = 2

// maxExpandedEnquiries bounds the provider calls spent on each fuller name.
const maxExpandedEnquiries = 4

// fullerNames returns the individual profile names found while searching a
// short keyword that extend it to a fuller name, in discovery order. A title
// such as "Haikal Satrio Dewandaru - Data Analyst" or "Haikal Satrio
// (@haikal_satrio)" yields "Haikal Satrio Dewandaru"; a page that merely
// mentions the word "Haikal" does not.
func fullerNames(q Query, profiles []Profile) []string {
	want := strings.Fields(searchWords(q.Name))
	if len(want) != 1 {
		return nil
	}
	out := []string{}
	seen := map[string]bool{strings.ToLower(q.Name): true}
	for _, p := range profiles {
		candidates := []string{p.Name}
		if name := observedName(p); name != "" {
			candidates = append(candidates, name)
		}
		for _, name := range candidates {
			name = strings.Join(strings.Fields(name), " ")
			if name == "" {
				continue
			}
			if expandsKeyword(want, name) && !seen[strings.ToLower(name)] {
				seen[strings.ToLower(name)] = true
				out = append(out, name)
			}
		}
		if len(out) >= maxExpandedNames {
			return out[:maxExpandedNames]
		}
	}
	if len(out) > maxExpandedNames {
		out = out[:maxExpandedNames]
	}
	return out
}

func expandsKeyword(keyword []string, name string) bool {
	if len(keyword) == 0 {
		return false
	}
	parts := strings.Fields(searchWords(name))
	if len(parts) < 2 || len(parts) > 5 {
		return false
	}
	if parts[0] != keyword[0] {
		return false
	}
	return plausiblePersonName(name)
}

// observedName returns the person's name a profile's indexed title states, or
// "". It lets discovery and ranking recognize the fuller name behind a short
// keyword before the destination page is fetched.
func observedName(p Profile) string {
	for _, fact := range p.Facts {
		if fact.Type != "search_title" && fact.Type != "page_title" {
			continue
		}
		if name, ok := profile.NameFromTitle(p.URL, fact.Value); ok {
			return name
		}
	}
	return ""
}

// expandShortName re-runs discovery with each fuller name a short keyword
// turned up. It spends only the budget the caller reserved, and it keeps the
// affiliation clue, so the fuller-name pages still have to mention the company
// to be admitted as candidates.
func (d *Discovery) expandShortName(ctx context.Context, q Query, r *Result, seen map[string]int, unavailable map[int]bool, reserve int) {
	names := fullerNames(q, r.Profiles)
	if len(names) == 0 {
		return
	}
	spent := 0
	for _, name := range names {
		next := q
		next.Name, next.Names = name, nil
		next.Username, next.Email, next.Platform = "", "", ""
		next.URL, next.URLs, next.Accounts, next.Focused = "", nil, nil, false
		next.Purpose, next.Topics = "", nil
		calls := 0
		for providerIndex, provider := range d.providers {
			if calls >= maxExpandedEnquiries || unavailable[providerIndex] {
				continue
			}
			if ctx.Err() != nil || r.Requests >= q.Budget || len(r.Profiles) >= q.Limit {
				return
			}
			budget := min(2, q.Budget-r.Requests-reserve-spent)
			limit := min(10, q.Limit-len(r.Profiles))
			if budget < 1 || limit < 1 {
				return
			}
			part := provider.Collect(ctx, Query{
				Name:             next.Name,
				Company:          q.Company,
				Location:         q.Location,
				Organizations:    q.Organizations,
				Site:             q.Site,
				DiscoverAccounts: q.DiscoverAccounts,
				Budget:           budget,
				Limit:            limit,
			})
			calls++
			spent += part.Requests
			r.Requests += part.Requests
			r.Events = append(r.Events, researchEvents(part.Events)...)
			for _, p := range part.Profiles {
				if len(r.Profiles) >= q.Limit {
					return
				}
				key := discoveryURLKey(p.URL)
				if key == "" {
					continue
				}
				if i, ok := seen[key]; ok {
					mergeProfileFacts(&r.Profiles[i], p)
					continue
				}
				p.DiscoveryBasis = "fuller name found in an indexed profile title for the short keyword; identity unverified"
				seen[key] = len(r.Profiles)
				r.Profiles = append(r.Profiles, p)
			}
		}
	}
}
