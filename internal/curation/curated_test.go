package curation

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

// One caption value that lists several accounts names several people, so it
// becomes one fact per person instead of one stranger-shaped value.
func TestSeveralTaggedPeopleBecomeSeparateFacts(t *testing.T) {
	got := Facts(domain.CaptionFact{Kind: domain.CaptionPerson, Value: "@v3ani19 @jjen_96"})
	if len(got) != 2 || got[0].Value != "@v3ani19" || got[1].Value != "@jjen_96" {
		t.Fatalf("combined handles: %+v", got)
	}
	if one := Facts(domain.CaptionFact{Kind: domain.CaptionPerson, Value: "Asher"}); len(one) != 1 || one[0].Value != "Asher" {
		t.Errorf("a single name was split: %+v", one)
	}
}

// A place's leading tag belongs to the account, not the place, and a caption's
// stray space before a comma is not part of its name.
func TestPlaceValueIsTidied(t *testing.T) {
	got := Facts(domain.CaptionFact{Kind: domain.CaptionPlace, Value: "@furaidon.id Green Lake City , Tangerang"})
	if len(got) != 1 || got[0].Value != "Green Lake City, Tangerang" {
		t.Fatalf("place: %+v", got)
	}
}

// A holiday greeting names a day, not an event someone attended, so it is not
// a detail a scammer could use to sound like they were there.
func TestHolidayGreetingIsNotAnEvent(t *testing.T) {
	for _, value := range []string{"hari raya Idul Fitri", "Selamat Hari Raya Idul Fitri", "Merry Christmas", "Gong xi fat chai"} {
		if Curated(domain.CaptionFact{Kind: domain.CaptionEvent, Value: value}) {
			t.Errorf("a greeting was kept as an event: %q", value)
		}
	}
	for _, value := range []string{"TECHCOMFEST 2026", "Christmas Charity Run", "New Year Music Festival"} {
		if !Curated(domain.CaptionFact{Kind: domain.CaptionEvent, Value: value}) {
			t.Errorf("a real event was dropped: %q", value)
		}
	}
}

// A date is when a plan is, not the plan; "Oct 23" is not something a stranger
// could ask about.
func TestDateAloneIsNotAPlan(t *testing.T) {
	if Curated(domain.CaptionFact{Kind: domain.CaptionPlan, Value: "Oct 23"}) {
		t.Error("a bare date was kept as a plan")
	}
	if Curated(domain.CaptionFact{Kind: domain.CaptionPlan, Value: "September 2021"}) {
		t.Error("a month and year were kept as a plan")
	}
	if !Curated(domain.CaptionFact{Kind: domain.CaptionPlan, Value: "moving to Jakarta"}) {
		t.Error("a real plan was dropped")
	}
}

// A model often copies a name in lower case. The place is still the place the
// caption names, and a single-word tie is still that person, not a phrase.
func TestLowercaseNamesAreRestored(t *testing.T) {
	for _, tc := range []struct {
		fact domain.CaptionFact
		want string
	}{
		{domain.CaptionFact{Kind: domain.CaptionPlace, Value: "kyoto", Quote: "Walking around Japan (this is around Kyoto actually)"}, "Kyoto"},
		{domain.CaptionFact{Kind: domain.CaptionPlace, Value: "kyoto", Quote: "this is around kyoto actually"}, "Kyoto"},
		{domain.CaptionFact{Kind: domain.CaptionPlace, Value: "kura sushi asakusa", Quote: "Kura Sushi Asakusa"}, "Kura Sushi Asakusa"},
		{domain.CaptionFact{Kind: domain.CaptionPlace, Value: "fushimi inari", Quote: "Fushimi inari and local cats we met"}, "Fushimi Inari"},
		{domain.CaptionFact{Kind: domain.CaptionPerson, Value: "rudy", Relation: "partner", Quote: "Kalo sama rudy"}, "Rudy"},
	} {
		got := Facts(tc.fact)
		if len(got) != 1 || got[0].Value != tc.want || !Curated(got[0]) {
			t.Errorf("lowercase %q became %+v (curated %v), want %q", tc.fact.Value, got, len(got) == 1 && Curated(got[0]), tc.want)
		}
	}
	for _, f := range []domain.CaptionFact{
		{Kind: domain.CaptionPlace, Value: "the beach", Quote: "a day at the beach"},
		{Kind: domain.CaptionPlace, Value: "home", Quote: "back home"},
		{Kind: domain.CaptionPerson, Value: "three of us", Relation: "relationship"},
		{Kind: domain.CaptionPerson, Value: "dia", Relation: "relationship"},
	} {
		got := Facts(f)
		if len(got) == 1 && Curated(got[0]) {
			t.Errorf("a phrase was kept as a name: %+v", got)
		}
	}
}
