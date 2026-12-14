package domain

import "testing"

// A stated tie is grouped by kind, not by the words the caption happened to
// use: "bapak" and "father" are both family, "paksu" and "suami" a partner.
func TestPersonRelationKindGroupsStatedTies(t *testing.T) {
	for rel, want := range map[string]string{
		"": "", "person": "", "relationship": "", "photographer": "other", "influencer": "other",
		"identity": "", "the owner": "",
		"child": "family", "son": "family", "anak": "family", "putri": "family",
		"bapak": "family", "father": "family", "my sister": "family",
		"spouse": "partner", "husband": "partner", "suami": "partner",
		"paksu": "partner", "boyfriend": "partner", "partner": "partner",
		"friend": "friend", "best friend": "friend", "teman": "friend", "sahabat": "friend",
		"supervisor": "colleague", "rekan kerja": "colleague", "mentor": "colleague",
	} {
		if got := PersonRelationKind(rel); got != want {
			t.Errorf("PersonRelationKind(%q) = %q, want %q", rel, got, want)
		}
	}
}

// Family beats a generic word that also appears: "anak teman" is a friend's
// child, still someone close through a family tie.
func TestPersonRelationKindPrefersFamilyOverOtherWords(t *testing.T) {
	for rel, want := range map[string]string{
		"anak teman":       "family",
		"suami sahabat":    "partner",
		"teman kerja":      "colleague",
		"Paksu Tercinta":   "partner",
		"  Sahabat  Lama ": "friend",
	} {
		if got := PersonRelationKind(rel); got != want {
			t.Errorf("PersonRelationKind(%q) = %q, want %q", rel, got, want)
		}
	}
}
