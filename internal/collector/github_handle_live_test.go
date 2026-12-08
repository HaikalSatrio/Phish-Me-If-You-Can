package collector

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveGitHubHandleCheck(t *testing.T) {
	if os.Getenv("PMIYC_LIVE") == "" {
		t.Skip("set PMIYC_LIVE=1 to run")
	}
	d := NewDiscovery(30 * time.Second)
	r := Result{}
	q := Query{Name: "Haikal Satrio Dewandaru", Limit: 5, Budget: 30}
	d.checkGitHubHandles(context.Background(), q, &r, map[string]bool{}, map[string]int{})
	for _, p := range r.Profiles {
		t.Logf("PROFILE %s | name=%q | login=%q | bio=%q", p.URL, p.Name, p.Login, p.Bio)
	}
	for _, part := range r.Access {
		t.Logf("ACCESS %s | %s", part.Host, part.Outcome)
	}
	for _, e := range r.Events {
		t.Logf("EVENT %s | %s | %s", e.Operation, e.Status, e.Detail)
	}
	page := d.page.Collect(context.Background(), Query{URL: "https://github.com/HaikalSatrio", Name: "Haikal Satrio Dewandaru", Budget: 2, Limit: 1})
	for _, p := range page.Profiles {
		t.Logf("RAW name=%q login=%q bio=%q", p.Name, p.Login, p.Bio)
		for _, f := range p.Facts {
			t.Logf("  FACT %s = %.100s", f.Type, f.Value)
		}
	}
	if len(r.Profiles) == 0 {
		t.Fatal("github.com/HaikalSatrio not found via handle check")
	}
}
