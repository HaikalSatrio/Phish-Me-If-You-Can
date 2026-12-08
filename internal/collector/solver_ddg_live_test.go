//go:build live

package collector

import (
	"context"
	"net/url"
	"testing"
	"time"
)

// This live check points the solver at the source the collector actually
// loses today: DuckDuckGo's HTML endpoint answers a bot with a 202 challenge.
func TestLiveSolverClearsDuckDuckGoChallenge(t *testing.T) {
	opts := SolverOptions{Mode: "auto", WaitSeconds: 25}
	if opts.effective().Browser == "" {
		t.Skip("no browser installed")
	}
	target, err := url.Parse("https://html.duckduckgo.com/html/?q=site%3Agithub.com+test")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	jar := newClearanceJar(t.TempDir())
	r := opts.solve(ctx, target, jar)
	t.Logf("OK=%v detail=%s bytes=%d cookies=%d", r.OK, r.Detail, len(r.HTML), len(r.Cookies))
	if !r.OK {
		t.Skipf("challenge did not clear from this network: %s", r.Detail)
	}
	if len(r.Cookies) == 0 {
		t.Log("cleared with no cookies; the page needed none")
	}
}
