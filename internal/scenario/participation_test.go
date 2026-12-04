package scenario

import (
	"context"
	"testing"
)

func TestUnsupportedParticipation(t *testing.T) {
	facts := map[string]Fact{
		"f1": {Category: "hobby", Label: "Hobby", Value: "Pokémon"},
		"f2": {Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026"},
	}
	ids := []string{"f1", "f2"}
	const subject = "Haikal Satrio Dewandaru"
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"subject attended an event", "Haikal Satrio Dewandaru attended TECHCOMFEST 2026 last year.", true},
		{"subject participated", "Haikal Satrio Dewandaru participated in the TECHCOMFEST 2026 finals.", true},
		{"subject joined a group", "Haikal Satrio Dewandaru joined a Pokémon community group.", true},
		{"subject competed", "Haikal Satrio Dewandaru competed in the Pokémon tournament.", true},
		{"possessive involvement", "An attacker could approach Haikal Satrio Dewandaru using his involvement in TECHCOMFEST 2026.", true},
		{"possessive membership", "An attacker could approach Haikal Satrio Dewandaru about her membership of a Pokémon club.", true},
		// Real output from this project's own narrator before the gate existed.
		{"real false claim about subject", "Haikal Satrio Dewandaru participated in the Red Campus Futurist Informatics Competition at Binus University.", true},
		{"real deliverable narration", "Haikal Satrio Dewandaru received an email from someone claiming to be a lecturer at Binus University.", true},
		{"short name with possessive", "An attacker could use Haikal's involvement in TECHCOMFEST 2026 to pose as a teaching assistant.", true},
		{"short name receiving", "Haikal might receive a call from a teaching assistant at Binus University.", true},
		{"short name attended", "Haikal attended TECHCOMFEST 2026 and is a member of a Pokémon group.", true},
		{"platform in prose", "An attacker could reference the TECHCOMFEST 2026 event on his Instagram profile.", true},
		// A generic "via social media" names no platform, so it makes no claim
		// the facts cannot support. It is vague, not false.
		// Real qwen3 output: a possessive chain that puts the affiliation and
		// the activity adjacent, so "participation" reads as the subject's.
		{"affiliation and participation", "Haikal's Binus University affiliation and Red Campus Futurist Informatics Competition participation create a pretext.", true},
		{"compound participation", "An attacker could cite Red Campus competition experience and TECHCOMFEST 2026 as familiar references.", false},
		// Denials are true and must survive: the tool exists to correct these
		// very claims, so a matcher that rejects the correction is broken.
		{"denial of participation", "The attacker could use Haikal's education even though he has not participated in the competition.", false},
		// "An attacker could claim Haikal attended" still puts the false claim
		// in front of a reader who skims. Kept strict on purpose.
		{"attacker action, not subject", "An attacker could pose as a TECHCOMFEST 2026 organizer and contact Haikal Satrio Dewandaru.", false},
		{"no subject named", "An attacker could pose as an organizer and mention TECHCOMFEST 2026.", false},
		{"attacker is the organizer", "An attacker posing as a teaching assistant at Binus University could approach Haikal Satrio Dewandaru about the competition.", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := unsupportedParticipation(c.text, subject, ids, facts) ||
				describesDeliveredMessage(c.text, subject) ||
				unsupportedPlatform(c.text, ids, facts)
			if got != c.want {
				t.Fatalf("%q = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

func TestUnsupportedEventClaim(t *testing.T) {
	// Real output from the starved fixture: a supplied bootcamp event licensed
	// inventing a Pokémon event and a CTF event that no fact supports.
	facts := map[string]Fact{
		"f1": {Category: "education", Label: "Education", Value: "Binus University"},
		"f2": {Category: "public_event", Label: "Event", Value: "Bootcamp Merdeka Siber"},
		"f3": {Category: "hobby", Label: "Hobby", Value: "Pokémon"},
	}
	ids := []string{"f1", "f2", "f3"}
	cases := []struct {
		text string
		want bool
	}{
		// "a Pokémon event" is vague but not a claim about a specific
		// activity, so only the activity nouns are checked. A phrase that
		// invents a tournament or competition is rejected; a bare "event"
		// framing a supplied value is allowed.
		{"An attacker could contact Haikal about a Security competitions (CTF) event.", true},
		{"An attacker could approach Haikal about a local Pokémon tournament.", true},
		{"An attacker could approach Haikal about Bootcamp Merdeka Siber.", false},
		{"An attacker could approach Haikal about the Bootcamp Merdeka Siber event.", false},
	}
	for _, c := range cases {
		if got := unsupportedEventClaim(c.text, ids, facts); got != c.want {
			t.Fatalf("unsupportedEventClaim(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestInventsAttackerIdentity(t *testing.T) {
	// Real output from this project's narrator. "Siti" is in no supplied fact.
	cases := []struct {
		text string
		want bool
	}{
		{"An attacker named 'Siti' claims to be a Red Campus committee member contacting Haikal.", true},
		{"An attacker called Budi could approach Haikal about the event.", true},
		{"An attacker known as \"Rina\" might pose as a lecturer.", true},
		{"An attacker posing as a teaching assistant could approach Haikal.", false},
		{"An attacker could pose as a Red Campus committee member.", false},
		{"An attacker could message Haikal about a Pokémon event.", false},
	}
	for _, c := range cases {
		if got := inventsAttackerIdentity(c.text); got != c.want {
			t.Fatalf("inventsAttackerIdentity(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestDescriptesDeliveredMessage(t *testing.T) {
	if !describesDeliveredMessage("Mira received an email from a lecturer.", "Mira") {
		t.Fatal("narrated delivery was not caught")
	}
	if !describesDeliveredMessage("Mira was contacted about the event.", "Mira") {
		t.Fatal("narrated contact was not caught")
	}
	if describesDeliveredMessage("An attacker could send Mira an email about the event.", "Mira") {
		t.Fatal("attacker-side action was wrongly rejected")
	}
}

func TestGenerateDropsClaimThatSubjectParticipated(t *testing.T) {
	// The collected page mentions the person; it does not prove they took
	// part. A narrative that states they attended an event is a false claim
	// about the subject and must not render next to their evidence.
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Event"}, MetCategories: []string{"hobby", "public_event"}}}
	exposed := []Fact{
		{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"},
		{Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"},
	}
	payload := narrativePayload(
		"community_event",
		"An attacker could use the public Pokémon interest and TECHCOMFEST 2026 to invite Mira to a community event.",
		"Mira attended TECHCOMFEST 2026 as a Pokémon community member, so an attacker could pose as an organizer and invite her to a follow-up meetup.",
		"The Pokémon interest and TECHCOMFEST 2026 line up.",
		[]string{"An attacker could pose as a TECHCOMFEST 2026 organizer and mention Pokémon."},
		[]string{"Check the organizer's official page."},
		[]string{"f1", "f2"},
	)
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{payload}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	if len(out) != 0 || trace.Ungrounded == 0 {
		t.Fatalf("claim that the subject attended was kept: %+v %+v", out, trace)
	}
}

func TestGenerateKeepsAttackerActionAboutEvent(t *testing.T) {
	// The same facts support a story about what an attacker could claim. Only
	// the false assertion about the subject was wrong, not the event itself.
	community := []Scenario{{ID: "community_event", Name: "Community event invite", Met: []string{"Hobby", "Event"}, MetCategories: []string{"hobby", "public_event"}}}
	exposed := []Fact{
		{Category: "hobby", Label: "Hobby / interest", Value: "Pokémon", Account: "Mira"},
		{Category: "public_event", Label: "Event", Value: "TECHCOMFEST 2026", Account: "Mira"},
	}
	payload := narrativePayload(
		"community_event",
		"An attacker could pose as a TECHCOMFEST 2026 organizer and approach Mira about a Pokémon side event.",
		"An attacker posing as a TECHCOMFEST 2026 organizer could approach Mira about a Pokémon community side event, citing the public listing to sound familiar.",
		"The TECHCOMFEST 2026 listing and the Pokémon interest make the approach look routine.",
		[]string{"An attacker could pose as a TECHCOMFEST 2026 organizer and mention Pokémon."},
		[]string{"Check the organizer's official page."},
		[]string{"f1", "f2"},
	)
	srv := ollamaStub(t, map[string]any{"scenarios": []map[string]any{payload}})
	defer srv.Close()
	out, trace := Generate(context.Background(), Config{URL: srv.URL, Model: "m"}, "Mira", community, exposed)
	if _, ok := out["community_event"]; !ok {
		t.Fatalf("grounded attacker-action narrative was dropped; trace %+v", trace)
	}
}