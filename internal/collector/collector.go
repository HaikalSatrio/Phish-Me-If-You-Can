package collector

import (
	"context"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

type Query struct {
	URLs             []string
	Names            []string
	Emails           []string
	Email            string
	Organizations    []string
	DiscoverAccounts bool
	Purpose          string
	Accounts         []domain.AccountClue
	Company          string
	Location         string
	URL              string
	Platform         string
	Name             string
	Username         string
	Limit            int
	Budget           int
	// Focused searches skip the bare name phrase when context clues exist, so
	// a search for a chosen person does not repeat the broad name search.
	Focused bool
	// Site adds a "site:" phrase, e.g. the institution domain of a chosen page.
	Site string
	// InstagramPosts asks for a long read of an Instagram profile given as a
	// URL: up to this many posts, a timeline page at a time. Zero reads the
	// usual short sample. InstagramAfter continues each username's read at
	// the cursor where an earlier one stopped.
	InstagramPosts int
	InstagramAfter map[string]string
	// SocialPosts asks for a long read of a non-Instagram social profile given
	// as a URL (Bluesky, Reddit, DEV): up to this many posts via the platform's
	// public API. Threads, X and Facebook have no login-free public API, so
	// they are reported as BLOCKED. Zero reads the usual short sample.
	SocialPosts int
	// GitHubCommits asks a Deep Search of a confirmed GitHub profile URL to
	// also read the author emails of the account's own public commits.
	GitHubCommits bool
	// Topics are details the subject's own posts revealed, such as places
	// and events; each becomes a "name" "topic" search phrase.
	Topics []string
	// Role is the position the subject's page states, such as "Cyber Security
	// Student". A focused search pairs it with the company so a name-only
	// page and a role-scoped page are both searched.
	Role string
}

type Profile struct {
	DiscoveryBasis string
	LinkedFrom     string
	FactSources    map[string]FactSource
	ResponseSHA256 string
	Rule           string
	Key            string
	Platform       string
	URL            string
	SourceURL      string
	Facts          []Fact
	ID             int64  `json:"id"`
	Login          string `json:"login"`
	Name           string `json:"name"`
	Company        string `json:"company"`
	Location       string `json:"location"`
	Email          string `json:"email"`
	Blog           string `json:"blog"`
	Type           string `json:"type"`
	Bio            string `json:"bio"`
}

type FactSource struct{ URL, RequestURL, ObservedAt, ResponseSHA256, Rule string }

type Fact struct{ Type, Value string }

type Event struct {
	Operation string
	Status    string
	Detail    string
}

type Result struct {
	Access     []domain.AccessEvent
	Research   []domain.ResearchStep
	Receipts   []domain.CollectionReceipt
	Profiles   []Profile
	Events     []Event
	Requests   int
	Incomplete bool
	Status     string
}

type Collector interface {
	Collect(context.Context, Query) Result
}
