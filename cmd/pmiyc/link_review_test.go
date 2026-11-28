package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
)

func TestReviewDisplaysLinkOriginAndUncertainty(t *testing.T) {
	var out bytes.Buffer
	printReviewCards(&out, []identity.ReviewCard{{CandidateID: "linked", URL: "https://instagram.com/mira_alt", LinkedFrom: "https://mira.example/", DiscoveryBasis: "explicit public account self-link; ownership unverified", Decision: "PENDING", LinkEvidence: []identity.LinkCard{{EvidenceID: "parent-profile_links", Quote: `[{"url":"https://instagram.com/mira_alt"}]`, Sources: []domain.Source{{URL: "https://mira.example/", ResponseSHA256: strings.Repeat("a", 64)}}}}}})
	for _, want := range []string{"Linked from:", "https://mira.example/", "Shared ownership is not verified.", "parent-profile_links", strings.Repeat("a", 64)} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("review omitted %q: %s", want, out.String())
		}
	}
}
