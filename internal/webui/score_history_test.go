package webui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

func TestPESHistoryAcrossPolicyChanges(t *testing.T) {
	s := newTestServer(t)
	var c domain.Case
	if err := storage.Read(filepath.Join(s.options.Root, "fixtures", "kevin.json"), &c); err != nil {
		t.Fatal(err)
	}
	current := s.policy
	s.policy = domain.Policy{}
	if err := storage.Read(filepath.Join(s.options.Root, "configs", "experimental-v2.json"), &s.policy); err != nil {
		t.Fatal(err)
	}
	const legacy = "aaaaaaaaaaaaaaaaaaaaaaaa"
	const first = "bbbbbbbbbbbbbbbbbbbbbbbb"
	const second = "cccccccccccccccccccccccc"
	const third = "dddddddddddddddddddddddd"
	if err := storage.WriteNew(filepath.Join(s.options.DataDir, legacy+".json"), c); err != nil {
		t.Fatal(err)
	}
	if err := s.save(first, c, Audit{Action: "import"}); err != nil {
		t.Fatal(err)
	}
	firstRecord, err := s.readSavedPES(first)
	if err != nil || firstRecord.Score == nil || firstRecord.Policy != s.policy.Version {
		t.Fatalf("missing saved assessment: %+v %v", firstRecord, err)
	}
	s.policy = current
	if err := s.save(second, c, Audit{Parent: first}); err != nil {
		t.Fatal(err)
	}
	if err := s.save(third, c, Audit{Parent: second}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{legacy: "were not recorded", first: "At save time:", second: "Scored with", third: "+0.00 points"} {
		loaded, err := s.read(id)
		if err != nil {
			t.Fatal(err)
		}
		v, err := s.view(id, loaded)
		if err != nil || !strings.Contains(v.ScoreHistory, want) || id != third && strings.Contains(v.ScoreHistory, "points since") {
			t.Fatalf("case %s history %q, err %v", id, v.ScoreHistory, err)
		}
		html := request(s, "GET", "/api/cases/"+id+"/report", nil, false)
		if html.Code != 200 || !strings.Contains(html.Body.String(), strings.TrimPrefix(want, "+")) {
			t.Fatalf("report omitted %q", want)
		}
	}
}
