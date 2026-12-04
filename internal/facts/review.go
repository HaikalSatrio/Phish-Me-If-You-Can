// Package facts records the subject's answers about individual public
// details: whether a number, address or other value is really theirs.
package facts

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
)

// Choice is one answer about one value.
type Choice struct {
	Category string `json:"category"`
	Value    string `json:"value"`
	Decision string `json:"decision"`
}

// Review records answers as a new case; the input is not modified. Answers
// that repeat the current one are left out, so the history only records
// changes. NOT_MINE keeps a value out of the score everywhere it appears;
// MINE lets a contact found away from the subject's own profile count.
func Review(input domain.Case, choices []Choice, reason string, at time.Time) (domain.Case, int, error) {
	reason = strings.TrimSpace(reason)
	if len(choices) == 0 || reason == "" {
		return input, 0, fmt.Errorf("fact review requires at least one decision and a reason")
	}
	if len(reason) > 2000 {
		return input, 0, fmt.Errorf("fact review reason is too long")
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
	current := domain.FactDecisions(c)
	timestamp := at.UTC().Format(time.RFC3339)
	seen := map[string]bool{}
	changed := 0
	for _, choice := range choices {
		category, value := strings.TrimSpace(choice.Category), strings.TrimSpace(choice.Value)
		if category == "" || value == "" {
			return input, 0, fmt.Errorf("fact review needs a category and a value")
		}
		if choice.Decision != "MINE" && choice.Decision != "NOT_MINE" && choice.Decision != "PENDING" {
			return input, 0, fmt.Errorf("fact decision must be MINE, NOT_MINE, or PENDING")
		}
		key := domain.FactKey(category, value)
		if seen[key] {
			return input, 0, fmt.Errorf("duplicate decision for %s", value)
		}
		seen[key] = true
		was := current[key]
		if was == choice.Decision || was == "" && choice.Decision == "PENDING" {
			continue
		}
		c.FactReviews = append(c.FactReviews, domain.FactReview{Category: category, Value: value, Decision: choice.Decision, At: timestamp, Reason: reason})
		changed++
	}
	if changed == 0 {
		return input, 0, fmt.Errorf("no fact decision changed")
	}
	if c.Search != nil {
		c.Search.UpdatedAt = timestamp
		c.Search.Events = append(c.Search.Events, domain.SearchEvent{At: timestamp, Operation: "review:fact", Status: c.Search.Status, Detail: fmt.Sprintf("Subject answered %d details; answers change what is scored, not the collected sources", changed)})
	}
	if c, err = evidence.Normalize(c); err != nil {
		return input, 0, err
	}
	return c, changed, nil
}
