package clues

import (
	"fmt"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func ev(id, cand, typ, value string) domain.Evidence {
	return domain.Evidence{ID: id, CandidateID: cand, Type: typ, Value: value, Status: "OBSERVED", Confidence: 0.8}
}

func find(cl []Clue, kind, value string) *Clue {
	for i := range cl {
		if cl[i].Kind == kind && strings.EqualFold(cl[i].Value, value) {
			return &cl[i]
		}
	}
	return nil
}

func caseFor(name string, candidates []domain.Candidate, evidence ...domain.Evidence) domain.Case {
	return domain.Case{Target: domain.Target{ID: "t", Name: name}, Candidates: candidates, Evidence: evidence}
}

func testCase(evidence ...domain.Evidence) domain.Case {
	return caseFor("Mira Example Putri",
		[]domain.Candidate{{ID: "a"}, {ID: "b"}, {ID: "c", Decision: "CONFIRM"}, {ID: "d", Decision: "REJECT"}},
		evidence...)
}

func want(t *testing.T, cl []Clue, kind, value, scope string) {
	t.Helper()
	c := find(cl, kind, value)
	if c == nil {
		t.Errorf("missing %s %q in %s", kind, value, dump(cl))
		return
	}
	if scope != "" && c.Scope != scope {
		t.Errorf("%s %q has scope %s, want %s", kind, value, c.Scope, scope)
	}
	if c.Quote == "" || c.Rule == "" || len(c.EvidenceIDs) == 0 {
		t.Errorf("%s %q lacks provenance: %+v", kind, value, *c)
	}
}

func none(t *testing.T, cl []Clue, kind, value string) {
	t.Helper()
	if c := find(cl, kind, value); c != nil {
		t.Errorf("unexpected %s %q: %+v", kind, value, *c)
	}
}

func dump(cl []Clue) string {
	var b strings.Builder
	for _, c := range cl {
		fmt.Fprintf(&b, "\n  %s/%s %q (%s)", c.Kind, c.Scope, c.Value, c.Rule)
	}
	return b.String()
}

func TestHeadlineRoleOrganizationTeamAndEvent(t *testing.T) {
	c := testCase(
		ev("e1", "a", "search_snippet", "Mira Example Putri. Cyber Security Student at Orbit University | CTF Player @ KILAT. KILAT Cyber Security Orbit University ..."),
		ev("e2", "a", "page_description", `105 likes, 0 comments - orbitcsc on June 22, 2025: "[𝐏𝐑𝐄𝐒𝐓𝐀𝐒𝐈: 𝐢𝐅𝐄𝐒𝐓 𝐎𝐔 𝟐𝟎𝟐𝟓] Selamat kepada Tim KILAT Kembali Ukir Prestasi 🔐 #ctfcompetition @mira.example"`),
	)
	cl := Extract(c)
	want(t, cl, "role", "Cyber Security Student", ScopeNearName)
	want(t, cl, "education", "Orbit University", "")
	want(t, cl, "role", "CTF Player", ScopeNearName)
	want(t, cl, "organization_label", "KILAT", "")
	want(t, cl, "membership", "KILAT", ScopePage)
	// The subject is tagged (@mira.example) in the post, so the event sits next to the name.
	want(t, cl, "event_label", "iFEST OU 2025", ScopeNearName)
	want(t, cl, "hashtag", "ctfcompetition", "")
	want(t, cl, "mention", "orbitcsc", "")
	want(t, cl, "mention", "mira.example", "")
	none(t, cl, "event_label", "CTF Player")
	none(t, cl, "education", "Cyber Security Orbit University")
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
	want(t, cl, "organization_label", "PT Bank Contoh", ScopeProfile)
	want(t, cl, "role", "Branch Manager", ScopeProfile)
}

func TestContacts(t *testing.T) {
	c := testCase(
		ev("e1", "a", "search_snippet", "Mira Example Putri — email mira.putri@example.org, WA 0812-3456-7890, info@example.org"),
		ev("e2", "a", "page_text", "Staff list: budi@example.org 081299990000. Contact Mira Example at +62 811 2222 3333 or mira@example.org"),
		ev("e3", "c", "page_links", "https://example.org https://wa.me/6281200001111"),
		ev("e4", "a", "page_links", "https://wa.me/6281288887777"),
	)
	cl := Extract(c)
	want(t, cl, "email", "mira.putri@example.org", ScopeNearName)
	want(t, cl, "phone", "081234567890", ScopeNearName)
	want(t, cl, "phone", "+6281122223333", ScopeNearName)
	want(t, cl, "email", "mira@example.org", ScopeNearName)
	want(t, cl, "phone", "+6281200001111", ScopeProfile)
	for _, bad := range []string{"info@example.org", "budi@example.org"} {
		none(t, cl, "email", bad)
	}
	none(t, cl, "phone", "081299990000")
	// A WhatsApp link on a page that only mentions the subject is the page owner's.
	none(t, cl, "phone", "+6281288887777")
}

func TestNoiseFilters(t *testing.T) {
	c := testCase(
		ev("e1", "c", "search_title", "Mira Example Putri - Deputy Project Manager Tonton sekarang at Contoso Group"),
		ev("e2", "c", "search_snippet", "Mira Example Putri. Memiliki pengalaman sebagai UI/UX Designer selama magang di PT Contoh. Tim Juara! Ini lomba"),
		ev("e3", "c", "page_title", "Mira Example Putri &amp; Head of Strategic Planning &amp; Assurance at Contoso Group"),
		ev("e4", "c", "page_description", "Alamat: 16830 · Jabatan: Wakil Ketua; Tanggal Lahir: 19/07/1990"),
	)
	cl := Extract(c)
	want(t, cl, "role", "Deputy Project Manager", "")
	want(t, cl, "role", "Head of Strategic Planning & Assurance", "")
	want(t, cl, "role", "Wakil Ketua", ScopeProfile)
	want(t, cl, "birth_info", "19/07/1990", ScopeProfile)
	for _, x := range cl {
		switch x.Value {
		case "Juara", "Ini lomba", "lomba", "PT", "UI/UX Designer selama magang", "Mira Example Putri", "16830":
			t.Errorf("noise kept: %+v", x)
		}
	}
}

// A bare "Born :" label is not a birth date: posts label a lost tumbler that
// way, and Wikipedia pages label fictional characters. Only a real four-digit
// year for a living person counts.
func TestBirthDateNeedsARealPerson(t *testing.T) {
	c := testCase(
		ev("e1", "c", "profile_description", "RIP my new baby tumbler. Born : Kyoto, 18 May 23. Known as lost item : 24 May 23"),
		ev("e2", "a", "page_text", "List of Mira Example Putri: The Secret of Blue Water characters. Mira Example Putri is a fictional character. Born : May 31, 1875. Species : Atlantean"),
		ev("e3", "c", "page_description", "Tanggal Lahir: 27 Oktober 1992 · Jabatan: Wakil Ketua"),
		ev("e4", "c", "profile_description", "Born : 19/07/1990"),
	)
	cl := Extract(c)
	want(t, cl, "birth_info", "27 Oktober 1992", ScopeProfile)
	want(t, cl, "birth_info", "19/07/1990", ScopeProfile)
	none(t, cl, "birth_info", "Kyoto, 18 May 23")
	none(t, cl, "birth_info", "May 31, 1875")
}

// A trip mentioned in prose is a genuine interest; the lexicon reads "trip"
// and "travel", not only the "-ing" forms.
func TestTravelHobbyFromProse(t *testing.T) {
	c := caseFor("Mira Example Putri",
		[]domain.Candidate{{ID: "ig", Decision: "CONFIRM"}},
		ev("p1", "ig", "instagram_post", `{"caption":"My Kyoto Trip 14-19 May 2023 in 11 sec"}`),
		ev("p2", "ig", "instagram_post", `{"caption":"My short trip recap, one more city visited"}`),
	)
	cl := Extract(c)
	want(t, cl, "hobby", "Travel", ScopeProfile)
}

// Personal details of other people on a page that only mentions the subject
// must not be attributed to the subject; the context of the page may be.
func TestPageScopeKeepsOnlyContext(t *testing.T) {
	c := caseFor("Rani Wijaya Kusuma", []domain.Candidate{{ID: "fb"}},
		ev("t", "fb", "search_title", "Minat Wa:082229883567 - Facebook"),
		ev("s", "fb", "search_snippet", "3 hari yang lalu ... Other posts. Rani Wijaya Kusuma ▻ KOMUNITAS BOARD GAME BANDUNG . 7m · Public · Yuk main bareng Daerah jaksel · May be ..."),
		ev("p", "fb", "page_title", "KOMUNITAS BOARD GAME BANDUNG | WTS kartu Lok Purwokerto 📍Tangsel"),
		ev("d", "fb", "page_description", "Hobi: memancing. Lokasi: Surabaya. Kontak 081311112222"),
	)
	cl := Extract(c)
	want(t, cl, "community", "KOMUNITAS BOARD GAME BANDUNG", ScopeNearName)
	want(t, cl, "hobby", "Board games", ScopeNearName)
	want(t, cl, "location", "Jakarta Selatan", ScopeNearName)
	for _, bad := range [][2]string{{"phone", "082229883567"}, {"phone", "081311112222"}, {"location", "Purwokerto"},
		{"location", "Tangsel"}, {"location", "Tangerang Selatan"}, {"location", "Surabaya"}, {"hobby", "Fishing"}} {
		none(t, cl, bad[0], bad[1])
	}
}

func TestOwnProfileLabeledFields(t *testing.T) {
	c := caseFor("Rani Wijaya Kusuma", []domain.Candidate{{ID: "li", DisplayName: "Rani Wijaya"}},
		ev("t", "li", "search_title", "Rani Wijaya - Data Analyst - LinkedIn"),
		ev("s", "li", "search_snippet", "Data Analyst | Contoso · Pengalaman: Komunitas Data Bandung · Pendidikan: Universitas Padjadjaran · Lokasi: Bandung · Hobi: futsal, fotografi dan K-Pop · 500+ koneksi"),
	)
	cl := Extract(c)
	want(t, cl, "organization_label", "Komunitas Data Bandung", ScopeProfile)
	want(t, cl, "education", "Universitas Padjadjaran", ScopeProfile)
	want(t, cl, "location", "Bandung", ScopeProfile)
	want(t, cl, "hobby", "Football / futsal", ScopeProfile)
	want(t, cl, "hobby", "Photography", ScopeProfile)
	want(t, cl, "hobby", "K-pop", ScopeProfile)
}

// A student number written behind its own label or a table separator is still
// the subject's when it sits right after the name.
func TestLabeledAndTabulatedStudentNumbers(t *testing.T) {
	c := caseFor("Brian Chaya", []domain.Candidate{{ID: "art"}, {ID: "tab"}, {ID: "bio"}},
		ev("a", "art", "search_snippet", "Articles Oleh: Brian Chaya | NIM 2702275251 Dosen Kelas : Irene"),
		ev("t", "tab", "search_snippet", "| Name\n| Nim\n| Role\n| Brian Chaya\n| 2902591220\n| Associate"),
		ev("b", "bio", "profile_description", "Brian Chaya. NIM: 2602123456 · Jakarta"),
	)
	cl := Extract(c)
	want(t, cl, "identifier", "2702275251", ScopeNearName)
	want(t, cl, "identifier", "2902591220", ScopeNearName)
	want(t, cl, "identifier", "2602123456", "")
}

func TestSchoolsRostersAndIdentifiers(t *testing.T) {
	c := caseFor("Rani Wijaya Kusuma", []domain.Candidate{{ID: "doc"}, {ID: "yt"}},
		ev("t", "doc", "search_title", "Tugas akhir kelas semester 1 kelas 9 SMP Nasional Satu (Nassa ..."),
		ev("s", "doc", "search_snippet", "14 Okt 2020 ... BUDI SANTOSO RANI WIJAYA KUSUMA MUSIK TRADISIONAL JAWA TENGAH + JAWA TIMUR ..."),
		ev("y", "yt", "search_snippet", "27 Mei 2025 ... ANDI PRATAMA 2802400001 RANI WIJAYA KUSUMA 2802459611."),
	)
	cl := Extract(c)
	want(t, cl, "education", "SMP Nasional Satu", ScopePage)
	want(t, cl, "identifier", "2802459611", ScopeNearName)
	// The roster neighbours ("MUSIK TRADISIONAL") are not the subject's hobby,
	// and another student's number is not the subject's.
	none(t, cl, "hobby", "Music")
	none(t, cl, "identifier", "2802400001")
}

func TestCaptionsAndHandles(t *testing.T) {
	post := `{"publisher_username":"rani_wijaya","url":"https://www.instagram.com/p/x/","caption":"Hello! I'm Rani Wijaya Kusuma from Orbit University. I am a member of Ini lomba apa ya? and will compete in TECHFEST 2026, kompetisi teknologi. Diselenggarakan oleh Fakultas Ilmu Komputer Universitas Brawijaya. Perkenalkan, saya [Nama Kamu] dari [Universitas Kamu] tag @teman #techfest2026 @techfest"}`
	c := caseFor("Rani Wijaya Kusuma", []domain.Candidate{{ID: "ig", Username: "rani_wijaya"}},
		ev("u", "ig", "username", "rani_wijaya"),
		ev("p", "ig", "instagram_post", post),
		ev("r", "ig", "search_snippet", "Dina and Rani Wijaya Kusuma. 2 reactions. Budi ▻ FORUM CATUR INDONESIA ..."),
	)
	cl := Extract(c)
	want(t, cl, "education", "Orbit University", ScopeProfile)
	// The event's organizer is not where the subject studies, and the
	// template blanks "[Nama Kamu]" and "[Universitas Kamu]" name nobody.
	for _, c := range cl {
		if strings.Contains(c.Value, "Brawijaya") || strings.Contains(c.Value, "Kamu") {
			t.Errorf("organizer or template blank read as a detail: %s %q (%s)", c.Kind, c.Value, c.Rule)
		}
	}
	want(t, cl, "membership", "Ini lomba apa ya", ScopeProfile)
	want(t, cl, "event_label", "TECHFEST 2026", ScopeProfile)
	want(t, cl, "hashtag", "techfest2026", "")
	want(t, cl, "mention", "techfest", "")
	want(t, cl, "community", "FORUM CATUR INDONESIA", ScopeNearName)
	want(t, cl, "hobby", "Chess", "")
	none(t, cl, "education", "Universitas Kamu")
	none(t, cl, "mention", "teman")
	none(t, cl, "event_label", "TECHFEST 2026, kompetisi")
}

// The same evidence must give the same clues for any subject name: short and
// long names, upper and lower case, reordered tokens and accents.
func TestConsistentAcrossNames(t *testing.T) {
	names := []struct{ target, written string }{
		{"Mira", "Mira"},
		{"Haikal Satrio Dewandaru", "HAIKAL SATRIO DEWANDARU"},
		{"haikal satrio dewandaru", "Haikal Satrio"},
		{"Siti Nur Aisyah Rahmawati", "Aisyah Rahmawati"},
		{"José Álvarez", "JOSE ALVAREZ"},
		{"Nguyen Van An", "Van An Nguyen"},
		{"O'Brien Kelly", "O'Brien Kelly"},
	}
	for _, n := range names {
		c := caseFor(n.target, []domain.Candidate{{ID: "fb"}, {ID: "li", DisplayName: n.written}},
			ev("s", "fb", "search_snippet", "1 hari yang lalu ... "+n.written+" ▻ KOMUNITAS LARI JAKARTA . 2h · Public · Ikut fun run, daerah jaktim · ..."),
			ev("t", "li", "search_title", n.written+" - Software Engineer - LinkedIn"),
			ev("l", "li", "search_snippet", "Software Engineer at Contoso Group · Pendidikan: SMAN 8 Jakarta · Lokasi: Depok"),
		)
		cl := Extract(c)
		t.Run(n.target, func(t *testing.T) {
			want(t, cl, "community", "KOMUNITAS LARI JAKARTA", ScopeNearName)
			want(t, cl, "hobby", "Running", ScopeNearName)
			want(t, cl, "location", "Jakarta Timur", ScopeNearName)
			want(t, cl, "role", "Software Engineer", ScopeProfile)
			want(t, cl, "organization_label", "Contoso Group", ScopeProfile)
			want(t, cl, "education", "SMAN 8 Jakarta", ScopeProfile)
			want(t, cl, "location", "Depok", ScopeProfile)
		})
	}
}

// A search can start from a one-word hint while the case already holds the
// full name. Reading clues against the hint makes every token a match, so a
// full name and the student number beside it would never be recognised.
func TestFullNameSurvivesAShortSearchName(t *testing.T) {
	c := caseFor("Haikal Satrio Dewandaru", []domain.Candidate{{ID: "doc"}},
		ev("s", "doc", "search_snippet", "27 Mei 2025 ... HAIKAL SATRIO DEWANDARU 2802459600."),
	)
	c.Search = &domain.SearchSession{Name: "haikal"}
	cl := Extract(c)
	want(t, cl, "identifier", "2802459600", ScopeNearName)
	want(t, cl, "name", "HAIKAL SATRIO DEWANDARU", ScopeNearName)

	// Another student's number in the same roster still belongs to them.
	c2 := caseFor("Haikal Satrio Dewandaru", []domain.Candidate{{ID: "doc"}},
		ev("s", "doc", "search_snippet", "ANDI PRATAMA 2802400001 HAIKAL SATRIO DEWANDARU 2802459600."),
	)
	c2.Search = &domain.SearchSession{Name: "haikal"}
	none(t, Extract(c2), "identifier", "2802400001")
}

// The subject's own post stating their full name is identity evidence even
// without a number beside it; a bare name in someone else's title is not.
func TestOwnPostStatesTheFullName(t *testing.T) {
	post := `{"publisher_username":"haikal_satrio","url":"https://www.instagram.com/p/x/","caption":"Hello everyone! I'm Haikal Satrio Dewandaru from Binus University."}`
	c := caseFor("Haikal Satrio Dewandaru", []domain.Candidate{{ID: "ig", Username: "haikal_satrio", Decision: "CONFIRM"}},
		ev("u", "ig", "username", "haikal_satrio"),
		ev("p", "ig", "instagram_post", post),
	)
	cl := Extract(c)
	want(t, cl, "name", "Haikal Satrio Dewandaru", ScopeProfile)

	other := caseFor("Mira Example Putri", []domain.Candidate{{ID: "c"}},
		ev("t", "c", "search_title", "Mira Example Putri - Deputy Project Manager at Contoso Group"),
	)
	none(t, Extract(other), "name", "Mira Example Putri")
}

func TestDeterministicOrder(t *testing.T) {
	c := testCase(ev("e1", "a", "search_snippet", "Mira Example Putri #b #a @z @y Student at Orbit University"))
	a, b := Extract(c), Extract(c)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatal("unstable output")
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].Value != b[i].Value || a[i].Scope != b[i].Scope {
			t.Fatal("unstable order")
		}
	}
}

// A place pinned in a post caption is where the post was made, not where the
// subject lives. Only an explicit living statement becomes a residence.
func TestPinnedPlaceIsNotResidence(t *testing.T) {
	c := testCase(
		ev("ig", "c", "instagram_post", `{"caption":"Holiday ke Japan 📍 Nara, Japan"}`),
		ev("ig2", "c", "instagram_post", `{"caption":"My short trip recap 📍 Singapore Oct 23"}`),
		ev("ig3", "c", "instagram_post", `{"caption":"Makan enak 📍 @furaidon.id Green Lake City, Tangerang"}`),
		ev("ig4", "c", "instagram_post", `{"caption":"Enak 📍@kimukatsuid"}`),
	)
	cl := Extract(c)
	want(t, cl, "place_visited", "Nara, Japan", ScopeProfile)
	none(t, cl, "location", "Nara, Japan")
	want(t, cl, "place_visited", "Singapore Oct 23", ScopeProfile)
	none(t, cl, "location", "Singapore Oct 23")
	none(t, cl, "location", "Singapore")
	// The mention before a place is not part of it; a bare mention is no place.
	want(t, cl, "place_visited", "Green Lake City, Tangerang", ScopeProfile)
	none(t, cl, "place_visited", "@kimukatsuid")
}

// A stated home is still a residence, even in a post.
func TestStatedResidenceIsLocation(t *testing.T) {
	c := testCase(
		ev("ig", "c", "instagram_post", `{"caption":"Tinggal di Bekasi sekarang"}`),
		ev("ig2", "c", "instagram_post", `{"caption":"Lokasi: Depok"}`),
	)
	cl := Extract(c)
	want(t, cl, "location", "Bekasi", ScopeProfile)
	want(t, cl, "location", "Depok", ScopeProfile)
}

// A university that hosts an event is where the subject competed, not where
// they study; student words keep the affiliation.
func TestEventVenueIsNotEducation(t *testing.T) {
	c := caseFor("Mira Example Putri", []domain.Candidate{{ID: "post", Decision: "CONFIRM"}, {ID: "bio", Decision: "CONFIRM"}, {ID: "news", Decision: "CONFIRM"}},
		ev("p", "post", "page_description", "Selamat kepada tim Orbit yang meraih prestasi dalam ajang Informatics Festival (iFest) 2025 di Universitas Orbit Raya! Anggota tim Juara 3: - Mira Example Putri - Budi Contoh"),
		ev("b", "bio", "page_description", "Mira Example Putri. Juara lomba CTF, mahasiswa di Universitas Kencana Jaya."),
		ev("n", "news", "page_description", "Mira Example Putri meraih juara Lomba Keamanan Siber 2024 yang diselenggarakan oleh Institut Teknologi Contoh."),
	)
	cl := Extract(c)
	none(t, cl, "education", "Universitas Orbit Raya")
	want(t, cl, "location_label", "Universitas Orbit Raya", "")
	none(t, cl, "education", "Institut Teknologi Contoh")
	want(t, cl, "education", "Universitas Kencana Jaya", "")
}

// A placing before an event name ("Juara 2 ...") is not part of the name;
// the year after it is.
func TestRankIsNotPartOfEventName(t *testing.T) {
	c := caseFor("Mira Example Putri", []domain.Candidate{{ID: "ig", Decision: "CONFIRM"}},
		ev("b", "ig", "page_description", "Mira Example Putri · CTF player · Juara 2 Orbit Hackfest 2026"),
	)
	cl := Extract(c)
	want(t, cl, "event_label", "Orbit Hackfest 2026", "")
	none(t, cl, "event_label", "2 Orbit Hackfest 2026")
}

// An acronym expansion can put the full event name several words after the
// first capitalized word. Keep the whole label instead of truncating it to
// "Campus Futurist Informatics Competition".
func TestEventNameKeepsLeadingCapitalizedWords(t *testing.T) {
	c := caseFor("Haikal Satrio Dewandaru", []domain.Candidate{{ID: "post", Decision: "CONFIRM"}},
		ev("p", "post", "page_description", "RECURSION 1.0 which stands for Red Campus Futurist Informatics Competition, is a national-scale annual event organized by HMIF FT-UH."),
	)
	cl := Extract(c)
	want(t, cl, "event_label", "Red Campus Futurist Informatics Competition", "")
	none(t, cl, "event_label", "Campus Futurist Informatics Competition")
}

// A confirmed group post is a page that mentions the subject, not their
// profile: numbers other members left there, and the group's topic, are not
// the subject's. Details next to the subject's name still count.
func TestConfirmedPostsAreNotTheSubjectsProfile(t *testing.T) {
	c := caseFor("Mira Example Putri", []domain.Candidate{
		{ID: "post", Decision: "CONFIRM", ProfileURL: "https://www.facebook.com/groups/1/posts/2/"},
		{ID: "sale", Decision: "CONFIRM", ProfileURL: "https://www.facebook.com/groups/1/posts/3/"},
		{ID: "doc", Decision: "CONFIRM", ProfileURL: "https://anyflip.com/abc/class-list/basic"},
		{ID: "ig", Decision: "CONFIRM", ProfileURL: "https://www.instagram.com/mira.putri/"},
	},
		ev("p1", "post", "search_title", "Minat Wa:0822 1111 2222 - Facebook"),
		ev("p2", "post", "search_snippet", "Mira Example Putri ikut grup ini. Hobi: memancing"),
		ev("s1", "sale", "search_snippet", "wts 3 pcs sprigatito, marill wa 0821 3333 4444"),
		ev("s2", "sale", "page_text", "Info lebih lanjut hubungi Mira Example Putri di 0813 5555 6666 ya"),
		ev("d1", "doc", "search_snippet", "Daftar siswa kelas 9: Budi Lain 0812 7777 8888, Mira Example Putri"),
		ev("i1", "ig", "page_links", "https://wa.me/6281299990000"),
	)
	cl := Extract(c)
	for _, other := range []string{"082211112222", "082133334444", "081277778888"} {
		for _, x := range cl {
			if x.Kind == "phone" && strings.Contains(strings.NewReplacer(" ", "", "-", "", "+62", "0").Replace(x.Value), other[1:]) {
				t.Errorf("another person's number read as the subject's: %+v", x)
			}
		}
	}
	want(t, cl, "phone", "081355556666", ScopeNearName)
	want(t, cl, "phone", "+6281299990000", ScopeProfile)
	for _, x := range cl {
		if x.CandidateID != "ig" && x.Scope == ScopeProfile {
			t.Errorf("content page read as the subject's profile: %+v", x)
		}
	}
}

// One university written with its alias and its faculty is one school: the
// parenthetical is dropped and the faculty does not become a second clue.
func TestOneSchoolOneEducationClue(t *testing.T) {
	c := caseFor("Mira Example Putri", []domain.Candidate{{ID: "li", Decision: "CONFIRM"}},
		ev("s", "li", "search_snippet", "Mira Example Putri · Pendidikan: Universitas Bina Nusantara (Binus) · School of Computer Science"),
	)
	cl := Extract(c)
	want(t, cl, "education", "Universitas Bina Nusantara", ScopeProfile)
	none(t, cl, "education", "Universitas Bina Nusantara (Binus)")
	none(t, cl, "education", "School of Computer Science")
}
