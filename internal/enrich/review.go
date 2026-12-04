package enrich

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
)

// RelationChoice is an operator decision on one extracted claim.
type RelationChoice struct {
	RelationID string `json:"relation_id"`
	Decision   string `json:"decision"`
}

// ReviewRelations records operator decisions on extracted claims and
// re-projects the company, role and education summaries. Accepting a claim
// makes it eligible for those summaries; it does not verify the source, the
// identity, or the claim's current truth, and it does not change PES inputs.
// Choices that repeat a claim's current decision are left out, so the review
// history only records changes. The input case is not modified.
func ReviewRelations(input domain.Case, choices []RelationChoice, reason string, at time.Time) (domain.Case, int, error) {
	reason = strings.TrimSpace(reason)
	if len(choices) == 0 || reason == "" {
		return input, 0, fmt.Errorf("claim review requires at least one decision and a reason")
	}
	if len(reason) > 2000 {
		return input, 0, fmt.Errorf("claim review reason is too long")
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return input, 0, err
	}
	var c domain.Case
	if err := json.Unmarshal(encoded, &c); err != nil {
		return input, 0, err
	}
	if c, err = evidence.Normalize(c); err != nil {
		return input, 0, err
	}
	index := map[string]int{}
	for i, r := range c.Relations {
		index[r.ID] = i
	}
	timestamp := at.UTC().Format(time.RFC3339)
	seen := map[string]bool{}
	changed := 0
	for _, choice := range choices {
		if choice.Decision != "ACCEPT" && choice.Decision != "REJECT" && choice.Decision != "PENDING" {
			return input, 0, fmt.Errorf("claim decision must be ACCEPT, REJECT, or PENDING")
		}
		i, ok := index[choice.RelationID]
		if !ok {
			return input, 0, fmt.Errorf("claim not found: %s", choice.RelationID)
		}
		if seen[choice.RelationID] {
			return input, 0, fmt.Errorf("duplicate decision for claim %s", choice.RelationID)
		}
		seen[choice.RelationID] = true
		r := &c.Relations[i]
		if domain.RelationDecision(*r) == choice.Decision {
			continue
		}
		r.Reviews = append(r.Reviews, domain.RelationReview{Decision: choice.Decision, At: timestamp, Reason: reason})
		changed++
	}
	if changed == 0 {
		return input, 0, fmt.Errorf("no claim decision changed")
	}
	Reproject(&c)
	if c.Search != nil {
		c.Search.UpdatedAt = timestamp
		c.Search.Events = append(c.Search.Events, domain.SearchEvent{At: timestamp, Operation: "review:relation", Status: c.Search.Status, Detail: fmt.Sprintf("Operator reviewed %d claims; accepted claims remain unverified source statements", changed)})
	}
	c, err = evidence.Normalize(c)
	if err != nil {
		return input, 0, err
	}
	return c, changed, nil
}
