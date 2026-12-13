package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestEmailCluesArePlainAddresses(t *testing.T) {
	for _, raw := range []string{"mira@example.org", "mira+lab@EXAMPLE.ORG", "mira.chen@research.example.org"} {
		if _, err := NormalizeEmailClue(raw); err != nil {
			t.Fatalf("valid clue rejected %q: %v", raw, err)
		}
	}
	for _, raw := range []string{"Mira <mira@example.org>", "mira@example.org OR site:evil.test", "mira@example.org\nother@example.org", "mira@localhost", ".mira@example.org", "mira..chen@example.org", "mira@example..org", "mira@-example.org", strings.Repeat("a", 65) + "@example.org"} {
		if _, err := NormalizeEmailClue(raw); err == nil {
			t.Fatalf("invalid or injected clue accepted: %q", raw)
		}
	}
	if got, _ := NormalizeEmailClue("mira+lab@EXAMPLE.ORG"); got != "mira+lab@example.org" {
		t.Fatalf("mailbox or domain normalization changed: %q", got)
	}
}

func TestOrganizationsAreBoundedAndDoNotMutateInput(t *testing.T) {
	raw := []string{" Orbit  Labs ", "orbit labs", "Cedar Community"}
	before := append([]string(nil), raw...)
	got, err := NormalizeOrganizations(raw)
	if err != nil || !reflect.DeepEqual(got, []string{"Orbit Labs", "Cedar Community"}) || !reflect.DeepEqual(raw, before) {
		t.Fatalf("normalization changed input or lost organization: %v %v", got, err)
	}
	for _, bad := range [][]string{{""}, {"Orbit\nLabs"}, {strings.Repeat("x", 151)}, {"A", "B", "C", "D", "E"}} {
		if _, err := NormalizeOrganizations(bad); err == nil {
			t.Fatalf("invalid organization list accepted: %q", bad)
		}
	}
}

// A bare "person" tag is not a family tie, while a stated child is.
func TestRelationClassMatchesWholeWords(t *testing.T) {
	for rel, want := range map[string]string{
		"person": "", "relationship": "", "photographer": "", "influencer": "",
		"child": "personal", "son": "personal", "anak": "personal", "partner": "personal",
		"best friend": "personal", "supervisor": "professional", "rekan kerja": "professional",
		"friends": "personal", "close friends": "personal",
	} {
		if got := RelationClass(rel); got != want {
			t.Errorf("RelationClass(%q) = %q, want %q", rel, got, want)
		}
	}
}
