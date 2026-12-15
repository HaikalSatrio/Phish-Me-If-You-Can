package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/identity"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func demo(t *testing.T, decision string) (domain.Case, domain.Policy) {
	t.Helper()
	var c domain.Case
	if err := storage.Read("../../fixtures/linked-accounts-demo.json", &c); err != nil {
		t.Fatal(err)
	}
	c, err := evidence.Normalize(c)
	if err != nil {
		t.Fatal(err)
	}
	var p domain.Policy
	if err := storage.Read("../../configs/experimental-v2.json", &p); err != nil {
		t.Fatal(err)
	}
	if decision == "" {
		return c, p
	}
	choices := []domain.CandidateDecision{}
	for _, x := range c.Candidates {
		choices = append(choices, domain.CandidateDecision{CandidateID: x.ID, Decision: decision})
	}
	c, err = identity.Review(c, choices, "Synthetic fixture review", time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return c, p
}

func render(t *testing.T, c domain.Case, p domain.Policy, auth *Authorization) string {
	t.Helper()
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Render(&b, Input{ID: "demo", Demo: true, Case: c, Report: r, Policy: p, Authorization: auth, GeneratedAt: time.Unix(0, 0)}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestReportCarriesEveryStep(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	out := render(t, c, p, &Authorization{Basis: "Own accounts", Scope: "Mira Example"})
	for _, want := range []string{
		"Synthetic demo case",
		"exposure</span>",
		"out of 100",
		"What gives you away",
		"Scam messages someone could write about you",
		"What to do first",
		"Pages you confirmed as yours",
		"About this check",
		"Own accounts",
		"Technical details for researchers",
		"Exposure score (PES)",
		"How the score is built",
		"Scenario prerequisites",
		"Public hooks",
		"Remediation cuts",
		"Limitations",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report misses %q", want)
		}
	}
	// Self-contained: no scripts and nothing fetched from elsewhere.
	for _, banned := range []string{"<script", "<link", "@import", "<iframe"} {
		if strings.Contains(out, banned) {
			t.Errorf("report contains %q", banned)
		}
	}
}

func TestReportExplainsMissingScore(t *testing.T) {
	c, p := demo(t, "")
	out := render(t, c, p, nil)
	if !strings.Contains(out, "We can&#39;t estimate your exposure yet") || !strings.Contains(out, "mark the ones that are really yours") || strings.Contains(out, "Remediation cuts") {
		t.Fatal("an unreviewed case should explain why it has no score and offer no cuts")
	}
	if !strings.Contains(out, "no permission was needed") {
		t.Fatal("the demo should say why it has no authorization record")
	}
}

func TestReportEscapesCollectedText(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	c.Target.Name = `<img src=x onerror=alert(1)>`
	out := render(t, c, p, nil)
	if strings.Contains(out, "<img") || !strings.Contains(out, "&lt;img") {
		t.Fatal("collected text must be escaped")
	}
}

func TestSourceURLSkipsLocalSearchEngine(t *testing.T) {
	ev := map[string]domain.Evidence{
		"a": {Sources: []domain.Source{{URL: "http://127.0.0.1:8888/search?q=x"}}},
		"b": {Sources: []domain.Source{{URL: "http://localhost/x"}, {URL: "https://example.org/p"}}},
	}
	if got := sourceURL([]string{"a"}, ev); got != "" {
		t.Fatalf("loopback source kept: %q", got)
	}
	if got := sourceURL([]string{"a", "b"}, ev); got != "https://example.org/p" {
		t.Fatalf("got %q", got)
	}
	if got := clean("‪Yohan‬"); got != "Yohan" {
		t.Fatalf("bidi marks kept: %q", got)
	}
}

func TestReportRendersNarrativeOnlyForOpenScenarios(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	// Seed a narrative for the first open scenario and a bogus closed id.
	_, seeds, _ := NarrationSeeds(Input{Case: c, Report: r, Policy: p})
	if len(seeds) == 0 {
		t.Fatal("expected at least one open scenario in the demo")
	}
	open := seeds[0].ID
	in := Input{ID: "demo", Demo: true, Case: c, Report: r, Policy: p, GeneratedAt: time.Unix(0, 0), NarrativeModel: "qwen2.5:7b", Narratives: map[string]Narrative{
		open:        {Summary: "Test narrative.", PersonalizedExample: "Test example about the person and two facts.", WhyBelievable: "These facts line up.", AttackerExamples: []string{"Test action."}, Mitigations: []string{"Test mitigation."}, FactsUsed: []string{"Email (x)"}},
		"no_such_x": {Summary: "should not appear", PersonalizedExample: "x", WhyBelievable: "x", AttackerExamples: []string{"x"}, Mitigations: []string{"y"}},
	}}
	var b bytes.Buffer
	if err := Render(&b, in); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"Test narrative.", "How it could look (an illustration, not a real message)", "Test example about the person and two facts.", "Why it could fool you", "These facts line up.", "How to spot it", "Model attacker examples", "Test action.", "Test mitigation.", "written by a local AI model", "qwen2.5:7b"} {
		if !strings.Contains(out, want) {
			t.Errorf("narrative report misses %q", want)
		}
	}
	if strings.Contains(out, "should not appear") {
		t.Error("a narrative for a scenario not in the report was rendered")
	}
}

func TestSourceKindSeparatesProfilesFromContent(t *testing.T) {
	cases := []struct {
		url     string
		kind    string
		profile bool
	}{
		{"https://www.instagram.com/haikal_satrio/", "Instagram profile", true},
		{"https://www.instagram.com/p/abc123/", "Instagram post", false},
		{"https://www.facebook.com/haikal.dewandaru/", "Facebook profile", true},
		{"https://www.facebook.com/groups/1625765377728736/posts/4113446878960561/", "Facebook group post", false},
		{"https://www.facebook.com/photo.php?fbid=1&set=gm.2&type=3", "Facebook photo", false},
		{"https://id.linkedin.com/in/haikal-satrio", "LinkedIn profile", true},
		{"https://www.youtube.com/watch?v=AbLEvmg0EaY", "YouTube video", false},
		{"https://anyflip.com/yiusi/pika/basic", "Document", false},
	}
	for _, c := range cases {
		kind, profile := sourceKind(c.url)
		if kind != c.kind || profile != c.profile {
			t.Errorf("sourceKind(%q) = %q/%v, want %q/%v", c.url, kind, profile, c.kind, c.profile)
		}
	}
}

func TestReportLabelsGroupPostsAsSourcesNotAccounts(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	for i := range c.Candidates {
		if c.Candidates[i].ID != "demo-instagram" {
			continue
		}
		c.Candidates[i].Label = "WTS - Facebook"
		c.Candidates[i].ProfileURL = "https://www.facebook.com/groups/1625765377728736/posts/4113446878960561/"
	}
	out := render(t, c, p, nil)
	for _, want := range []string{
		"Confirmed profiles",
		"Other public sources",
		"Pages you confirmed as yours",
		"Facebook group post",
		"isn't another account and doesn't prove you posted it",
		"that mention you",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report misses %q", want)
		}
	}
	if strings.Contains(out, "Accounts confirmed as the subject's") {
		t.Error("group posts are still framed as confirmed accounts")
	}
}

func TestReportShowsPageTitlesInFull(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	for i := range c.Candidates {
		if c.Candidates[i].ID == "demo-instagram" {
			c.Candidates[i].DisplayName = "Minat Wa:0822 2988 3567 - Facebook"
		}
	}
	out := render(t, c, p, nil)
	plain, _, _ := strings.Cut(out, "Technical details for researchers")
	// The person needs the full number to tell whether the page is theirs.
	if !strings.Contains(plain, "Minat Wa:0822 2988 3567 - Facebook") {
		t.Error("a page title was altered in the plain report")
	}
}

// A search that only partly finished has no score, but the facts found so
// far already decide which scam messages can be written, so the report and
// the narrator still get them.
func TestPartialSearchStillShowsScamMessages(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	r.PES, r.Attributions, r.Remediation = nil, nil, nil
	r.Coverage, r.MinimumCoverage = 0.4, 0.75
	in := Input{ID: "demo", Demo: true, Case: c, Report: r, Policy: p, GeneratedAt: time.Unix(0, 0)}

	b := Brief(c, r, scenarioThreshold(in))
	if b.Scored || len(b.Messages) == 0 || !b.Messages[0].Possible || !strings.Contains(b.Messages[0].Why, "Universitas Orbit") {
		t.Fatalf("partial search briefing: %+v", b)
	}
	if !strings.Contains(b.Next, "based only on the pages read so far") {
		t.Errorf("next: %q", b.Next)
	}
	_, seeds, facts := NarrationSeeds(in)
	if len(seeds) == 0 || len(facts) == 0 {
		t.Fatalf("narrator gets nothing on a partial search: %d seeds, %d facts", len(seeds), len(facts))
	}

	r.IdentityStates = map[string]string{}
	in.Report = r
	if _, seeds, _ := NarrationSeeds(in); seeds != nil {
		t.Error("nothing confirmed, yet the narrator was asked")
	}
}

// A narrator given only bare tags writes a template. The public sentence a
// value came from, and the reader's note on how a scammer would name it, must
// travel with the fact so the story can be concrete.
func TestNarrationSeedsCarryFactTexture(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	const value = "Trading card games"
	r.DerivedFacts = append(r.DerivedFacts, domain.DerivedFact{Category: "hobby", Value: value, Quote: "weekendnya main " + value + " bareng komunitas", Scope: "profile"})
	c.CaptionFacts = append(c.CaptionFacts, domain.CaptionFact{Kind: domain.CaptionHobby, Value: value, Quote: "weekendnya main " + value + " bareng komunitas", Use: "ask about the next meetup", Useful: true})
	in := Input{ID: "demo", Demo: true, Case: c, Report: r, Policy: p, GeneratedAt: time.Unix(0, 0)}

	_, seeds, facts := NarrationSeeds(in)
	if len(seeds) == 0 {
		t.Fatal("demo should open at least one scenario")
	}
	for _, f := range facts {
		if !strings.EqualFold(f.Value, value) {
			continue
		}
		if f.Quote == "" || f.Use == "" {
			t.Fatalf("fact texture not attached: %+v", f)
		}
		return
	}
	t.Fatalf("texture fact %q never reached the narrator: %+v", value, facts)
}

// Even without a local model, an open scenario must read like a sentence about
// this person, not a list of tags: it names how the message would read and,
// when available, quotes the public text behind a detail.
func TestBriefingWithoutModelComposesScenarioSentence(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	in := Input{ID: "demo", Demo: true, Case: c, Report: r, Policy: p, GeneratedAt: time.Unix(0, 0)}
	b := Brief(c, r, scenarioThreshold(in))
	if len(b.Messages) == 0 || !b.Messages[0].Possible {
		t.Fatalf("no open message: %+v", b.Messages)
	}
	why := b.Messages[0].Why
	if strings.HasPrefix(why, "A scammer could mention ") {
		t.Fatalf("deterministic briefing is still a flat tag list: %q", why)
	}
	if !strings.Contains(why, "would read as") && !strings.Contains(why, "would sound like") {
		t.Errorf("open message does not describe how the message reads: %q", why)
	}
	if !strings.Contains(why, "A public page already says") {
		t.Errorf("open message dropped the public quote behind a hook: %q", why)
	}
}

func TestReportListsDetailsTheSubjectRejected(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	rows := ReviewFacts(c, r)
	if len(rows) == 0 || rows[0].Status != "counted" {
		t.Fatalf("demo should have counted details: %+v", rows)
	}
	pick := rows[0]
	c.FactReviews = []domain.FactReview{{Category: pick.Category, Value: pick.Value, Decision: "NOT_MINE", At: "2026-12-01T00:00:00Z", Reason: "not mine"}}
	out := render(t, c, p, nil)
	plain, _, _ := strings.Cut(out, "Technical details for researchers")
	if !strings.Contains(plain, "Details we didn't count") || !strings.Contains(plain, "You said this isn&#39;t yours") {
		t.Error("a detail the subject rejected is not explained in the report")
	}
	r, _ = scoring.Calculate(c, p)
	for _, f := range ReviewFacts(c, r) {
		if domain.FactKey(f.Category, f.Value) == domain.FactKey(pick.Category, pick.Value) && f.Status != "not_mine" {
			t.Errorf("rejected detail still %s", f.Status)
		}
	}
}

func TestPublicFigureLearnsWhyPublishedDetailsDoNotCount(t *testing.T) {
	c, p := demo(t, "CONFIRM")
	r, err := scoring.Calculate(c, p)
	if err != nil {
		t.Fatal(err)
	}
	candidate := r.DerivedFacts[0].CandidateID
	published := []string{"Universitas Contoh", "Rock climbing", "Jakarta Marathon"}
	for _, v := range published[:2] {
		r.HeldFacts = append(r.HeldFacts, domain.HeldFact{CandidateID: candidate, Category: "hobby", Value: v, Reason: "common_knowledge", Outlets: []string{"wikipedia.org", "kompas.com"}})
	}
	if b := Brief(c, r, 0.75); b.Public != "" {
		t.Fatalf("two published details already call the subject a public figure: %q", b.Public)
	}
	r.HeldFacts = append(r.HeldFacts, domain.HeldFact{CandidateID: candidate, Category: "public_event", Value: published[2], Reason: "common_knowledge", Outlets: []string{"detik.com"}})
	b := Brief(c, r, 0.75)
	if !strings.HasPrefix(b.Public, "3 details about you, such as Jakarta Marathon and Rock climbing,") || !strings.Contains(b.Public, "never ask for money") {
		t.Fatalf("public figure note: %q", b.Public)
	}
	r.PublishedOn = []string{"wikipedia.org", "detik.com"}
	if b := Brief(c, r, 0.75); !strings.HasPrefix(b.Public, "You appear on wikipedia.org and detik.com. Details published there, such as Jakarta Marathon and Rock climbing,") {
		t.Fatalf("public figure note with the sites: %q", b.Public)
	}
	r.HeldFacts = r.HeldFacts[:1]
	if b := Brief(c, r, 0.75); !strings.HasPrefix(b.Public, "You appear on wikipedia.org and detik.com. Details published there, such as Universitas Contoh,") {
		t.Fatalf("a confirmed encyclopedia page alone is enough: %q", b.Public)
	}
	r.HeldFacts = r.HeldFacts[:0]
	for _, v := range published {
		r.HeldFacts = append(r.HeldFacts, domain.HeldFact{CandidateID: candidate, Category: "hobby", Value: v, Reason: "common_knowledge", Outlets: []string{"wikipedia.org", "kompas.com"}})
	}
	for _, f := range ReviewFacts(c, r) {
		if f.Value == "Rock climbing" && (f.Status != "common_knowledge" || !strings.Contains(f.Note, "wikipedia.org and kompas.com")) {
			t.Fatalf("published detail row: %+v", f)
		}
	}
}

// Under the PES 1.0 draft policy the report shows the 0-10 score with its
// vector, the metric table instead of weighted dimensions, and the same
// sections otherwise.
func TestReportOnThePES10Scale(t *testing.T) {
	c, _ := demo(t, "CONFIRM")
	var p domain.Policy
	if err := storage.Read("../../configs/pes-1.0-draft.json", &p); err != nil {
		t.Fatal(err)
	}
	out := render(t, c, p, nil)
	for _, want := range []string{"out of 10<", "PES:1.0-draft/CC:", "Contact channel", "Scenario readiness", "How the score is built", "What gives you away", "Scam messages someone could write about you"} {
		if !strings.Contains(out, want) {
			t.Errorf("PES 1.0 report misses %q", want)
		}
	}
	for _, unwanted := range []string{"out of 100", "weighted mean of five measures"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("PES 1.0 report still says %q", unwanted)
		}
	}
}

func TestWithoutHashtagsKeepsPlainWords(t *testing.T) {
	for in, want := range map[string]string{
		"#jogjakarta #yogyakarta #ratuboko": "",
		"Wat Pho #bangkok":                  "Wat Pho",
		"Jakarta Marathon":                  "Jakarta Marathon",
	} {
		if got := withoutHashtags(in); got != want {
			t.Errorf("withoutHashtags(%q) = %q, want %q", in, got, want)
		}
	}
}

// One organisation written several ways is one row to answer about, while its
// faculty stays a separate row and other categories keep their exact key.
func TestOneOrganisationIsOneReviewRow(t *testing.T) {
	base := factGroupKey("education", "Bina Nusantara University")
	for _, v := range []string{"Universitas Bina Nusantara", "Universitas Bina Nusantara (Binus)"} {
		if got := factGroupKey("education", v); got != base {
			t.Errorf("%q groups as %q, want %q", v, got, base)
		}
	}
	if factGroupKey("education", "School of Computer Science") == base {
		t.Error("a faculty and its university became one row")
	}
	if factGroupKey("location", "Jakarta") != domain.FactKey("location", "Jakarta") {
		t.Error("a location should keep its exact key")
	}
}

// The scenario hooks and remediation steps also show one school once, however
// its name was spelled on the pages.
func TestOneOrganisationIsOneHookAndOneStep(t *testing.T) {
	a := &domain.Attributions{Facts: []domain.Attribution{
		{Category: "education", Value: "Bina Nusantara University", CandidateID: "x"},
		{Category: "education", Value: "Universitas Bina Nusantara", CandidateID: "y"},
	}}
	if got := keyFacts(domain.Scenario{Met: []string{"education"}}, a); len(got) != 1 {
		t.Fatalf("scenario hooks: %v", got)
	}
	o := domain.RemediationOption{Actions: []domain.RemediationStep{
		{Category: "education", Value: "Bina Nusantara University", CandidateID: "x"},
		{Category: "education", Value: "Universitas Bina Nusantara", CandidateID: "y"},
	}}
	opt := cutOption(o, true, func(id string) string { return id }, true)
	if len(opt.Steps) != 1 || len(opt.Steps[0].Where) != 2 {
		t.Fatalf("remediation steps: %+v", opt.Steps)
	}
}

// The plain-language finding lists one school, not each spelling, while other
// buckets keep their own dedupe rule.
func TestOneOrganisationIsOneFindingValue(t *testing.T) {
	study := bucketFor("education")
	if dedupeKey("education", "Bina Nusantara University", study) != dedupeKey("education", "Universitas Bina Nusantara", study) {
		t.Error("two spellings of one school were listed twice")
	}
	phone := bucketFor("phone")
	if dedupeKey("phone", "+62 812-3456-7890", phone) != dedupeKey("phone", "081234567890", phone) {
		t.Error("the phone rule stopped matching one number written two ways")
	}
}
