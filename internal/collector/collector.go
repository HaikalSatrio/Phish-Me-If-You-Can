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
