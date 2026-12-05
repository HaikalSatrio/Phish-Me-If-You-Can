package webui

import (
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
)

func TestDeeperInputForwardTheCandidateRole(t *testing.T) {
	seed := domain.Candidate{ID: "x", DisplayName: "Mira Anindya", ProfileURL: "https://www.linkedin.com/in/mira-observed", Decision: "CONFIRM"}
	c := domain.Case{Search: &domain.SearchSession{Name: "Mira"}, Candidates: []domain.Candidate{seed}}
	c.Relations = []domain.Relation{{CandidateID: "x", Kind: "employment", Role: "Security Engineer", Organization: "Orbit Labs"}}
	in, err := deeperInput(c, seed)
	if err != nil {
		t.Fatal(err)
	}
	if in.Role != "Security Engineer" {
		t.Fatalf("candidate role not forwarded: %+v", in)
	}
	// A summary role the extraction already kept outranks a relation.
	seed.Role = "Data Science Student"
	c.Candidates = []domain.Candidate{seed}
	in, err = deeperInput(c, seed)
	if err != nil {
		t.Fatal(err)
	}
	if in.Role != "Data Science Student" {
		t.Fatalf("candidate summary role not preferred: %+v", in)
	}
}

func TestDeeperCluesPreferTheFullerNameTheSubjectStated(t *testing.T) {
	seed := domain.Candidate{ID: "ig", DisplayName: "Mira Example", ProfileURL: "https://www.instagram.com/mira/", Decision: "CONFIRM"}
	c := domain.Case{Target: domain.Target{Name: "Mira Example Putri"}, Search: &domain.SearchSession{Name: "Mira Example"}, Candidates: []domain.Candidate{seed}}
	c.CaptionFacts = []domain.CaptionFact{{CandidateID: "ig", Kind: domain.CaptionPerson, Value: "Mira Example Putri", Relation: "identity", Source: domain.CaptionFromModel, Useful: true}}
	in, err := deeperInput(c, seed)
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "Mira Example Putri" {
		t.Fatalf("known fuller name was dropped: %q", in.Name)
	}
	shown := deeperClues(c)[seed.ID]
	if shown.Name != "Mira Example Putri" || shown.NameOrigin != "posts" {
		t.Fatalf("dialog does not say the name came from the posts: %+v", shown)
	}
}

func TestDeeperCluesUseSelectedIdentityInsteadOfOriginalInput(t *testing.T) {
	c := domain.Case{Target: domain.Target{Name: "Mira"}, Search: &domain.SearchSession{Name: "Mira", Username: "old-input", Company: "Old Company", Location: "Old City"}}
	seed := domain.Candidate{ID: "selected", DisplayName: "Mira Anindya Putri", ProfileURL: "https://github.com/mira-observed", Company: "Orbit Labs", Location: "Test City", Decision: "CONFIRM"}
	c.Candidates = []domain.Candidate{seed}
	in, err := deeperInput(c, seed)
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "Mira Anindya Putri" || len(in.Accounts) != 1 || in.Accounts[0].Username != "mira-observed" || in.Accounts[0].Platform != "github" || in.Company != "Orbit Labs" || in.Location != "Test City" {
		t.Fatalf("selected identity was not forwarded: %+v", in)
	}
	shown := deeperClues(c)[seed.ID]
	if shown.Name != in.Name || shown.NameOrigin != "candidate" || shown.Username != in.Accounts[0].Username || shown.Platform != in.Accounts[0].Platform {
		t.Fatalf("displayed defaults differ from submitted defaults: %+v", shown)
	}
	if c.Search.Name != "Mira" || c.Search.Username != "old-input" {
		t.Fatal("original clues were mutated")
	}
}

func TestDeeperNameCanComeFromTheDisplayedProfileTitle(t *testing.T) {
	c := domain.Case{Search: &domain.SearchSession{Name: "Mira"}, Candidates: []domain.Candidate{{ID: "x", ProfileURL: "https://www.linkedin.com/in/mira-observed", Label: "Mira Anindya Putri - Orbit University"}}}
	got := deeperClues(c)["x"]
	if got.Name != "Mira Anindya Putri" || got.Username != "mira-observed" || got.NameOrigin != "candidate" {
		t.Fatalf("observed profile title not used: %+v", got)
	}
	if c.Search.Name != "Mira" {
		t.Fatal("search identity was rewritten")
	}
}

func TestDeeperCluesNeverTreatPostsOrOldHandlesAsSelectedAccount(t *testing.T) {
	for _, raw := range []string{"https://github.com/mira-observed/issues/3", "https://www.instagram.com/p/example/", "https://people.example/mira"} {
		c := domain.Case{Search: &domain.SearchSession{Name: "Mira", Username: "old-input", Accounts: []domain.AccountClue{{Platform: "github", Username: "old-input"}}}, Candidates: []domain.Candidate{{ID: "x", ProfileURL: raw}}}
		got := deeperClues(c)["x"]
		if got.Username != "" || got.Platform != "" || got.NameOrigin != "search" {
			t.Fatalf("invented a selected account from %s: %+v", raw, got)
		}
	}
}

func TestDeeperCluesUseAnchoredPersonalSiteTitle(t *testing.T) {
	c := domain.Case{Search: &domain.SearchSession{Name: "Mira"}}
	for _, title := range []string{"Mira Anindya Putri - Security Engineer", "Mira Anindya Putri | Portfolio"} {
		seed := domain.Candidate{ID: "personal", DisplayName: "Mira Anindya", Label: title, ProfileURL: "https://portfolio.example/"}
		c.Candidates = []domain.Candidate{seed}
		got := deeperClues(c)[seed.ID]
		if got.Name != "Mira Anindya Putri" || got.NameOrigin != "candidate" || got.Username != "" {
			t.Fatalf("personal-site title ignored or handle invented: %+v", got)
		}
	}
	for _, title := range []string{"Mira builds better websites - News", "Other Person - Portfolio", "Miranda Putri - Portfolio", "Mira Anindya Putri"} {
		seed := domain.Candidate{ID: "unrelated", Label: title, ProfileURL: "https://news.example/"}
		if got := candidateName(c, seed); got != "" {
			t.Fatalf("non-profile headline became a name: %q -> %q", title, got)
		}
	}
}
