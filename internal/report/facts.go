package report

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// FactRow is one public detail for the subject to check: a value, where it
// was found, and whether it counts. Status is counted, mine (counted and
// confirmed), needs_confirmation, not_mine, stale or common_knowledge.
type FactRow struct {
	Category string  `json:"category"`
	Label    string  `json:"label"`
	Value    string  `json:"value"`
	Status   string  `json:"status"`
	Note     string  `json:"note"`
	Quote    string  `json:"quote,omitempty"`
	Places   []Place `json:"places"`
}

var factNotes = map[string]string{
	"needs_confirmation": "Found next to your name on a page that isn't your profile, so it may be someone else's. It counts only if you say it's yours.",
	"not_mine":           "You said this isn't yours, so it is not counted anywhere.",
	"stale":              "This is too old for a believable message today, so it is not counted.",
	"common_knowledge":   "This is already published for everyone, so knowing it doesn't make a message more believable. It is not counted.",
	"mine":               "You confirmed this is yours.",
	"counted":            "",
}

var factOrder = map[string]int{"needs_confirmation": 0, "counted": 1, "mine": 1, "stale": 2, "common_knowledge": 2, "not_mine": 3}

// ReviewFacts lists every detail the score uses and every detail it holds
// back, one row per value, so the subject can say what is really theirs.
func ReviewFacts(c domain.Case, r domain.Report) []FactRow {
	cards := cardMap(c)
	name := accountNamer(cards)
	answers := domain.FactDecisions(c)
	rows := []FactRow{}
	index := map[string]int{}
	placed := map[string]bool{}
	add := func(cat, value, status, quote, candidate string, outlets []string) {
		value = clean(value)
		if value == "" {
			return
		}
		key := cat + "|" + factGroupKey(cat, value)
		if status == "counted" && answers[domain.FactKey(cat, value)] == "MINE" {
			status = "mine"
		}
		i, ok := index[key]
		if !ok {
			i = len(rows)
			index[key] = i
			rows = append(rows, FactRow{Category: cat, Label: category(cat), Value: value, Status: status, Note: factNotes[status], Quote: quote, Places: []Place{}})
		} else if factOrder[status] < factOrder[rows[i].Status] {
			// The same value can be counted on one page and waiting on
			// another; show the state that needs the subject first.
			rows[i].Status, rows[i].Note = status, factNotes[status]
		}
		if status == "common_knowledge" && rows[i].Status == status && len(outlets) > 0 {
			rows[i].Note = fmt.Sprintf("Already published on %s, so knowing it doesn't make a message more believable. It is not counted.", joinHuman(outlets))
		}
		if candidate != "" && !placed[key+"|"+candidate] {
			placed[key+"|"+candidate] = true
			kind, _ := sourceKind(cards[candidate].URL)
			rows[i].Places = append(rows[i].Places, Place{Name: name(candidate), Kind: kind, URL: cards[candidate].URL})
		}
	}
	byID := map[string]domain.Evidence{}
	for _, e := range c.Evidence {
		byID[e.ID] = e
	}
	for _, id := range scoredIDs(r) {
		if e, ok := byID[id]; ok {
			add(e.Type, e.Value, "counted", "", e.CandidateID, nil)
		}
	}
	for _, f := range r.DerivedFacts {
		add(f.Category, f.Value, "counted", f.Quote, f.CandidateID, nil)
	}
	for _, h := range r.HeldFacts {
		add(h.Category, h.Value, h.Reason, h.Quote, h.CandidateID, h.Outlets)
	}
	sort.SliceStable(rows, func(i, j int) bool { return factOrder[rows[i].Status] < factOrder[rows[j].Status] })
	return rows
}

// orgCategories are the kinds of value where one organisation is written
// several ways: "Bina Nusantara University", "Universitas Bina Nusantara" and
// "Universitas Bina Nusantara (Binus)" are one place to answer about. Other
// categories keep the exact-value key.
var orgCategories = map[string]bool{
	"education": true, "workplace": true, "employment": true,
	"organization_label": true, "membership": true, "school": true,
}

var (
	trailingAlias  = regexp.MustCompile(`\s*\([^()]*\)\s*$`)
	universityWord = regexp.MustCompile(`(?i)\buniversity\b`)
)

// factGroupKey merges the spellings of one organisation into a single row so
// the subject answers once, while FactKey still identifies the exact value a
// stored decision was given for.
func factGroupKey(cat, value string) string {
	if !orgCategories[cat] {
		return domain.FactKey(cat, value)
	}
	v := strings.TrimSpace(trailingAlias.ReplaceAllString(value, ""))
	v = universityWord.ReplaceAllString(v, "universitas")
	words := strings.Fields(strings.ToLower(v))
	sort.Strings(words)
	return cat + "|" + strings.Join(words, " ")
}

// dedupeKey collapses the spellings of one organisation to one entry while
// keeping the bucket's own rule for phone numbers and email aliases.
func dedupeKey(cat, value string, b bucket) string {
	if orgCategories[cat] {
		return factGroupKey(cat, value)
	}
	return b.dedupe(value)
}
