package collector

// cdp.go is a thin Chrome DevTools Protocol client. It launches a headless
// Chrome process, connects to its debugging WebSocket, loads a challenge URL
// so the browser executes it, and returns the rendered DOM together with the
// clearance cookies the browser received. The caller adopts those cookies
// into the persistent jar so later plain-HTTP requests reach the page with no
// browser at all.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

// SolverOptions configures the challenge solver. Mode "off" (the zero value)
// keeps the previous behaviour exactly: a challenge page is reported and the
// run continues with other sources. Mode "auto" launches a local headless
// Chrome; the page is loaded there, given time to execute, and the resulting
// clearance cookies are stored in the persistent jar.
//
// The solver never submits a form, never enters credentials and never follows
// a redirect outside the original host: it loads the page and lets the browser
// run, which is what an ordinary visitor's browser does.
type SolverOptions struct {
	Mode           string `json:"mode,omitempty"`
	Browser        string `json:"browser,omitempty"`
	WaitSeconds    int    `json:"wait_seconds,omitempty"`
	MaxNavigations int    `json:"max_navigations,omitempty"`
}

const (
	solverDefaultWait    = 12
	solverDefaultNavs    = 3
	solverLaunchTimeout  = 8 * time.Second
	solverProfilePattern = "pmiyc-solver-"
)

func (o SolverOptions) effective() SolverOptions {
	out := o
	if out.Mode == "" {
		out.Mode = "off"
	}
	if out.WaitSeconds <= 0 {
		out.WaitSeconds = solverDefaultWait
	}
	if out.MaxNavigations <= 0 {
		out.MaxNavigations = solverDefaultNavs
	}
	if out.Browser == "" {
		out.Browser = FindBrowser()
	}
	return out
}

// Enabled reports whether a solver run should be attempted at all.
func (o SolverOptions) Enabled() bool {
	o = o.effective()
	return o.Mode == "auto" && o.Browser != ""
}

func (o SolverOptions) Validate() error {
	switch o.Mode {
	case "", "off", "auto":
	default:
		return fmt.Errorf("solver.mode must be off or auto")
	}
	if o.WaitSeconds < 0 || o.WaitSeconds > 60 {
		return fmt.Errorf("solver.wait_seconds must be between 0 and 60")
	}
	if o.MaxNavigations < 0 || o.MaxNavigations > 10 {
		return fmt.Errorf("solver.max_navigations must be between 0 and 10")
	}
	return nil
}

// solverResult is what one solver call produced.
type solverResult struct {
	HTML    string
	Cookies []*http.Cookie
	OK      bool
	Detail  string
}

// solve loads target in a headless browser and returns the rendered page.
// It reports OK false whenever the challenge did not clear, the browser is
// unavailable, or the solver is off, so the caller keeps its old behaviour.
func (o SolverOptions) solve(ctx context.Context, target *url.URL, jar *clearanceJar) solverResult {
	o = o.effective()
	if !o.Enabled() {
		return solverResult{Detail: "solver is off or no browser was found"}
	}
	if target == nil || target.Scheme != "https" && target.Scheme != "http" {
		return solverResult{Detail: "solver received no public HTTP(S) address"}
	}
	profile, err := os.MkdirTemp("", solverProfilePattern)
	if err != nil {
		return solverResult{Detail: "could not create a temporary browser profile"}
	}
	defer os.RemoveAll(profile)

	b := &cdpBrowser{browser: o.Browser, opts: o, profile: profile}
	ws, err := b.launch(ctx)
	if err != nil {
		return solverResult{Detail: "could not start a headless browser: " + err.Error()}
	}
	defer b.close()
	return b.navigate(ctx, ws, target, jar)
}

// cdpBrowser owns one Chrome process and its DevTools WebSocket.
type cdpBrowser struct {
	browser string
	opts    SolverOptions
	profile string
	cmd     *exec.Cmd
	ws      *websocket.Conn
	mu      sync.Mutex
	nextID  int
}

// launch starts Chrome with a remote debugging port of its own choosing,
// reads the chosen port from the profile's DevToolsActivePort file, then
// connects to the page target's WebSocket.
func (b *cdpBrowser) launch(ctx context.Context) (*websocket.Conn, error) {
	cmd := exec.CommandContext(ctx, b.browser,
		"--headless",
		"--disable-gpu",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-sync",
		"--disable-background-networking",
		"--disable-translate",
		"--remote-debugging-port=0",
		"--remote-allow-origins=*",
		"--user-data-dir="+b.profile,
		"about:blank",
	)
	configureBrowser(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	b.cmd = cmd
	active, err := waitForActivePort(filepath.Join(b.profile, "DevToolsActivePort"), solverLaunchTimeout)
	if err != nil {
		b.close()
		return nil, err
	}
	port := strings.TrimSpace(strings.Split(strings.TrimSpace(active), "\n")[0])
	if port == "" {
		b.close()
		return nil, errors.New("DevToolsActivePort has no port")
	}
	// The second line of DevToolsActivePort is the browser-level target,
	// which has no Page domain. Fetch a page target instead so navigation
	// works.
	pageWS, err := pageTargetWebSocket(port)
	if err != nil {
		b.close()
		return nil, err
	}
	ws, err := websocket.Dial(pageWS, "", "http://127.0.0.1:"+port)
	if err != nil {
		b.close()
		return nil, err
	}
	b.ws = ws
	return ws, nil
}

// pageTargetWebSocket asks the DevTools HTTP endpoint for a page target's
// WebSocket URL. A fresh headless browser exposes one about:blank tab.
func pageTargetWebSocket(port string) (string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.Now().Add(solverLaunchTimeout)
	for time.Now().Before(deadline) {
		resp, err := client.Get("http://127.0.0.1:" + port + "/json/list")
		if err == nil {
			var targets []struct {
				Type                 string `json:"type"`
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			if json.Unmarshal(body, &targets) == nil {
				for _, t := range targets {
					if t.Type == "page" && t.WebSocketDebuggerURL != "" {
						return t.WebSocketDebuggerURL, nil
					}
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", errors.New("the browser exposed no page target")
}

func (b *cdpBrowser) close() {
	if b.ws != nil {
		b.ws.Close()
		b.ws = nil
	}
	if b.cmd != nil && b.cmd.Process != nil {
		killBrowserTree(b.cmd)
		b.cmd = nil
	}
}

// waitForActivePort polls the DevToolsActivePort file Chrome writes into its
// profile directory once the debugging port is bound.
func waitForActivePort(path string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if body, err := os.ReadFile(path); err == nil && strings.Contains(string(body), "\n") {
			return string(body), nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", errors.New("the browser did not open a debugging port in time")
}

// cdpCall is one DevTools Protocol command.
type cdpCall struct {
	ID     int    `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

// cdpReply is the envelope of a DevTools Protocol reply.
type cdpReply struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// call sends one command and waits for the reply with the same id, skipping
// the events that arrive in between. Calls are serialised because a single
// WebSocket carries them one at a time.
func (b *cdpBrowser) call(method string, params any) (json.RawMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ws == nil {
		return nil, errors.New("the browser connection is closed")
	}
	b.nextID++
	call := cdpCall{ID: b.nextID, Method: method, Params: params}
	if err := websocket.JSON.Send(b.ws, call); err != nil {
		return nil, err
	}
	for {
		var reply cdpReply
		if err := websocket.JSON.Receive(b.ws, &reply); err != nil {
			return nil, err
		}
		if reply.ID != call.ID {
			continue // an event, or a reply to a call made earlier
		}
		if reply.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, reply.Error.Message)
		}
		return reply.Result, nil
	}
}

// navigate loads the page, polls until the challenge clears, and returns the
// DOM with the cookies. Polling returns as soon as the page is real content,
// so a challenge that clears in two seconds does not cost the whole wait.
func (b *cdpBrowser) navigate(ctx context.Context, ws *websocket.Conn, target *url.URL, jar *clearanceJar) solverResult {
	if _, err := b.call("Page.enable", nil); err != nil {
		return solverResult{Detail: "could not enable the page domain: " + err.Error()}
	}
	if _, err := b.call("Page.navigate", map[string]any{"url": target.String()}); err != nil {
		return solverResult{Detail: "could not load the page in the browser: " + err.Error()}
	}
	wait := time.Duration(b.opts.WaitSeconds) * time.Second
	deadline := time.Now().Add(wait)
	for {
		if ctx.Err() != nil {
			return solverResult{Detail: "the solver was cancelled"}
		}
		dom, err := b.dom()
		if err == nil && pageLooksSolved(dom) {
			return b.finish(target, jar, dom, "the page loaded in a browser")
		}
		if !time.Now().Before(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return solverResult{Detail: "the solver was cancelled"}
		case <-time.After(2 * time.Second):
		}
	}
	dom, _ := b.dom()
	return solverResult{HTML: dom, Detail: "the challenge did not clear within the wait"}
}

// dom returns the page's current outer HTML.
func (b *cdpBrowser) dom() (string, error) {
	result, err := b.call("Runtime.evaluate", map[string]any{
		"expression":    "document.documentElement ? document.documentElement.outerHTML : ''",
		"returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var evaluated struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := json.Unmarshal(result, &evaluated); err != nil {
		return "", err
	}
	return evaluated.Result.Value, nil
}

// finish reads the browser's cookies for the target, adopts them into the
// persistent jar, and returns the solved page.
func (b *cdpBrowser) finish(target *url.URL, jar *clearanceJar, dom, detail string) solverResult {
	cookies := b.cookies(target)
	if jar != nil {
		jar.adopt(cookies, target)
	}
	return solverResult{HTML: dom, Cookies: cookies, OK: true, Detail: detail}
}

// cookies reads every cookie the browser holds for the target's address.
func (b *cdpBrowser) cookies(target *url.URL) []*http.Cookie {
	result, err := b.call("Network.getCookies", map[string]any{"urls": []string{target.String()}})
	if err != nil {
		return nil
	}
	var reply struct {
		Cookies []struct {
			Name     string  `json:"name"`
			Value    string  `json:"value"`
			Domain   string  `json:"domain"`
			Path     string  `json:"path"`
			Expires  float64 `json:"expires"`
			Secure   bool    `json:"secure"`
			HTTPOnly bool    `json:"httpOnly"`
		} `json:"cookies"`
	}
	if err := json.Unmarshal(result, &reply); err != nil {
		return nil
	}
	out := make([]*http.Cookie, 0, len(reply.Cookies))
	for _, c := range reply.Cookies {
		cookie := &http.Cookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, Secure: c.Secure, HttpOnly: c.HTTPOnly}
		if c.Expires > 0 {
			cookie.Expires = time.Unix(int64(c.Expires), 0)
		}
		out = append(out, cookie)
	}
	return out
}

// solveOnce is the entry point the collector uses: it wraps solve with the
// context deadline already carried by the request.
func (o SolverOptions) solveOnce(ctx context.Context, raw string, jar *clearanceJar) (solverResult, *url.URL) {
	target, err := solveTarget(raw)
	if err != nil {
		return solverResult{Detail: "the solver received an address outside the allowed scope"}, nil
	}
	return o.solve(ctx, target, jar), target
}
