package webui

import (
	"context"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/collector"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// A caption knows a partner only by the @handle it tagged. The person's own
// page states their name, so the fact carries both, and a caption that calls
// them by first name joins that same person instead of showing up twice.
func TestTaggedPersonTakesTheNameTheirPageStates(t *testing.T) {
	facts := []domain.CaptionFact{
		{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@hieronimusrudy", Relation: "partner", Useful: true},
		{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "rudy", Relation: "partner", Useful: true},
		{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@jjen_96", Relation: "friends", Useful: true},
	}
	got := applyTaggedName(facts, map[string]bool{"ig": true}, "hieronimusrudy", "Rudy Hieronimus")
	if got[0].Value != "Rudy Hieronimus (@hieronimusrudy)" || got[1].Value != got[0].Value {
		t.Fatalf("the handle and the first name did not become one person: %+v", got[:2])
	}
	if got[2].Value != "@jjen_96" {
		t.Errorf("another person's tag was rewritten: %q", got[2].Value)
	}
}

// A name the caption already states is kept as it is, and a caption that tags
// two accounts is not one of them.
func TestTaggedNameLeavesOtherCaptionsAlone(t *testing.T) {
	facts := []domain.CaptionFact{
		{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Asher", Relation: "child", Useful: true},
		{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@jjen_96 @v3ani19", Relation: "friends", Useful: true},
	}
	got := applyTaggedName(facts, map[string]bool{"ig": true}, "jjen_96", "Jenny")
	if got[0].Value != "Asher" || got[1].Value != "@jjen_96 @v3ani19" {
		t.Fatalf("a caption was rewritten wrongly: %+v", got)
	}
}

// Only people the posts name as close are looked up, and only their own page
// supplies the name; a page that answers with another login is ignored.
func TestReadTaggedProfilesReadsOnlyClosePeople(t *testing.T) {
	var asked []string
	s := newTestServer(t)
	client := collectorFunc(func(_ context.Context, q collector.Query) collector.Result {
		asked = append(asked, q.URL)
		switch {
		case strings.Contains(q.URL, "hieronimusrudy"):
			return collector.Result{Status: "SUCCESS", Requests: 1, Profiles: []collector.Profile{{Login: "hieronimusrudy", Name: "Rudy Hieronimus", URL: q.URL}}}
		case strings.Contains(q.URL, "jenny"):
			return collector.Result{Status: "SUCCESS", Requests: 1, Profiles: []collector.Profile{{Login: "another", Name: "Someone Else", URL: q.URL}}}
		}
		return collector.Result{Status: "EMPTY", Requests: 1}
	})
	c := domain.Case{
		CaptionFacts: []domain.CaptionFact{
			{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@hieronimusrudy", Relation: "partner", Useful: true},
			{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@someone", Relation: "person", Useful: true},
			{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@jenny", Relation: "friends", Useful: true},
			{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@b_ivana", Relation: "person", Useful: true},
			{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Asher", Relation: "child", Useful: true},
		},
	}
	used := s.readTaggedProfiles(context.Background(), client, &c, []string{"ig"}, 10)
	if used != 2 || len(asked) != 2 {
		t.Fatalf("read %v with %d requests", asked, used)
	}
	for _, a := range asked {
		if strings.Contains(a, "b_ivana") {
			t.Errorf("a bare tag was looked up: %v", asked)
		}
	}
	if c.CaptionFacts[0].Value != "Rudy Hieronimus (@hieronimusrudy)" {
		t.Errorf("the profile name was not kept: %q", c.CaptionFacts[0].Value)
	}
	if c.CaptionFacts[2].Value != "@jenny" {
		t.Errorf("a page with another login named this person: %q", c.CaptionFacts[2].Value)
	}
}

// With no budget left for the follow-up search, the pages of tagged people are
// not read at all.
func TestReadTaggedProfilesKeepsBudgetForTheFollowUp(t *testing.T) {
	s := newTestServer(t)
	c := domain.Case{CaptionFacts: []domain.CaptionFact{{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "@hieronimusrudy", Relation: "partner", Useful: true}}}
	calls := 0
	client := collectorFunc(func(context.Context, collector.Query) collector.Result {
		calls++
		return collector.Result{Status: "SUCCESS", Requests: 1}
	})
	if used := s.readTaggedProfiles(context.Background(), client, &c, []string{"ig"}, 4); used != 0 || calls != 0 {
		t.Fatalf("spent %d requests over %d calls with no budget", used, calls)
	}
}
