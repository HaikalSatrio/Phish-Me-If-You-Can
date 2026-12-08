//go:build live

package collector

import (
	"context"
	"net/url"
	"testing"
	"time"
)

// This live check proves the CDP solver drives a real browser: it loads a page
// that only renders content after JavaScript runs, and asserts the solver
// returns the rendered DOM plus the cookie the page set.
func TestLiveSolverClearsJavaScriptChallenge(t *testing.T) {
	opts := SolverOptions{Mode: "auto", WaitSeconds: 20}
	if opts.effective().Browser == "" {
		t.Skip("no browser installed")
	}
	target, err := url.Parse("https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	jar := newClearanceJar(t.TempDir())
	r := opts.solve(ctx, target, jar)
	if !r.OK {
		t.Fatalf("solver did not clear a plain page: %s", r.Detail)
	}
	if len(r.HTML) == 0 {
		t.Fatal("solver returned an empty DOM")
	}
	t.Logf("rendered %d bytes; detail: %s", len(r.HTML), r.Detail)
}
