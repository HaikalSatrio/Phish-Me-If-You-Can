package clues

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func ev(id, cand, typ, value string) domain.Evidence {
	return domain.Evidence{ID: id, CandidateID: cand, Type: typ, Value: value, Status: "OBSERVED", Confidence: 0.8}
}

func find(cl []Clue, kind, value string) *Clue {
	for i := range cl {
		if cl[i].Kind == kind && cl[i].Value == value {
			return &cl[i]
		}
	}
	return nil
}

func testCase(evidence ...domain.Evidence) domain.Case {
	return domain.Case{
		Target:     domain.Target{ID: "t", Name: "Mira Example Putri"},
		Candidates: []domain.Candidate{{ID: "a"}, {ID: "b"}, {ID: "c", Decision: "CONFIRM"}, {ID: "d", Decision: "REJECT"}},
		Evidence:   evidence,
	}
}

func TestHeadlineRoleOrganizationTeamAndEvent(t *testing.T) {
	c := testCase(
		ev("e1", "a", "search_snippet", "Mira Example Putri. Cyber Security Student at Orbit University | CTF Player @ KILAT. KILAT Cyber Security Orbit University ..."),
		ev("e2", "a", "page_description", `105 likes, 0 comments - orbitcsc on June 22, 2025: "[𝐏𝐑𝐄𝐒𝐓𝐀𝐒𝐈: 𝐢𝐅𝐄𝐒𝐓 𝐎𝐔 𝟐𝟎𝟐𝟓] Selamat kepada Tim KILAT Kembali Ukir Prestasi 🔐 #ctfcompetition @mira.example"`),
	)
	cl := Extract(c)
	for _, want := range []struct{ kind, value string }{
		{"role", "Cyber Security Student"},
		{"education", "Orbit University"},
		{"role", "CTF Player"},
		{"organization_label", "KILAT"},
		{"membership", "KILAT"},
		{"event_label", "iFEST OU 2025"},
		{"hashtag", "ctfcompetition"},
		{"mention", "orbitcsc"},
		{"mention", "mira.example"},
	} {
		if find(cl, want.kind, want.value) == nil {
			t.Errorf("missing %s %q in %+v", want.kind, want.value, cl)
		}
	}
	if find(cl, "event_label", "CTF Player") != nil {
		t.Error("role read as event")
	}
	if find(cl, "education", "Cyber Security Orbit University") != nil {
		t.Error("longer headline form of an organization kept")
	}
	got := find(cl, "role", "Cyber Security Student")
	if got.Quote == "" || len(got.EvidenceIDs) != 1 || got.EvidenceIDs[0] != "e1" || got.Rule == "" {
		t.Errorf("clue lacks provenance: %+v", got)
	}
}

func TestUnboundAndRejectedCandidatesAreNotRead(t *testing.T) {
	c := testCase(
		ev("e1", "b", "search_snippet", "Budi Lain. Branch Manager at PT Bank Contoh"),
		ev("e2", "d", "search_snippet", "Mira Example Putri. Branch Manager at PT Bank Contoh"),
		ev("e3", "c", "search_snippet", "Branch Manager at PT Bank Contoh"),
	)
	cl := Extract(c)
	for _, x := range cl {
		if x.CandidateID != "c" {
			t.Fatalf("clue from unbound or rejected candidate: %+v", x)
		}
	}
	if find(cl, "organization_label", "PT Bank Contoh") == nil {
		t.Fatalf("confirmed candidate not read: %+v", cl)
	}
}

func TestContacts(t *testing.T) {
	c := testCase(
		ev("e1", "a", "search_snippet", "Mira Example Putri — email mira.putri@example.org, WA 0812-3456-7890, info@example.org"),
		ev("e2", "a", "page_text", "Staff list: budi@example.org 081299990000. Contact Mira Example at +62 811 2222 3333 or mira@example.org"),
		ev("e3", "a", "page_links", "https://example.org https://wa.me/6281200001111"),
	)
	cl := Extract(c)
	for _, want := range []struct{ kind, value string }{
		{"email", "mira.putri@example.org"}, {"phone", "081234567890"},
		{"phone", "+6281122223333"}, {"email", "mira@example.org"}, {"phone", "+6281200001111"},
	} {
		if find(cl, want.kind, want.value) == nil {
			t.Errorf("missing %s %q in %+v", want.kind, want.value, cl)
		}
	}
	for _, bad := range []string{"info@example.org", "budi@example.org", "081299990000"} {
		if find(cl, "email", bad) != nil || find(cl, "phone", bad) != nil {
			t.Errorf("unrelated contact kept: %s", bad)
		}
	}
}

func TestNoiseFilters(t *testing.T) {
	c := testCase(
		ev("e1", "a", "search_title", "Mira Example Putri - Deputy Project Manager Tonton sekarang at Contoso Group"),
		ev("e2", "a", "search_snippet", "Mira Example Putri. Memiliki pengalaman sebagai UI/UX Designer selama magang di PT Contoh. Tim Juara! Ini lomba"),
		ev("e3", "a", "page_title", "Mira Example Putri &amp; Head of Strategic Planning &amp; Assurance at Contoso Group"),
	)
	cl := Extract(c)
	if find(cl, "role", "Deputy Project Manager") == nil || find(cl, "role", "Head of Strategic Planning & Assurance") == nil {
		t.Errorf("role trimming failed: %+v", cl)
	}
	for _, x := range cl {
		switch x.Value {
		case "Juara", "Ini lomba", "lomba", "PT", "UI/UX Designer selama magang", "Mira Example Putri":
			t.Errorf("noise kept: %+v", x)
		}
	}
}

func TestDeterministicOrder(t *testing.T) {
	c := testCase(ev("e1", "a", "search_snippet", "Mira Example Putri #b #a @z @y Student at Orbit University"))
	a, b := Extract(c), Extract(c)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatal("unstable output")
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].Value != b[i].Value {
			t.Fatal("unstable order")
		}
	}
}
