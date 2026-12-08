package captions

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scenario"
)

func TestModelErrorNoteNamesUnreachableServer(t *testing.T) {
	dial := &url.Error{Op: "Post", URL: "http://127.0.0.1:11434/api/chat", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}
	if got := modelErrorNote(dial); !strings.Contains(got, "not reachable") {
		t.Fatalf("dial error note = %q", got)
	}
	if got := modelErrorNote(fmt.Errorf("wrap: %w", context.DeadlineExceeded)); !strings.Contains(got, "timed out") {
		t.Fatalf("timeout note = %q", got)
	}
	if got := modelErrorNote(errors.New("local model answered HTTP 404")); !strings.Contains(got, "HTTP 404") {
		t.Fatalf("generic note = %q", got)
	}
	if modelErrorNote(nil) != "" {
		t.Fatal("nil error must add nothing")
	}
}

func TestCurateReportsUnreachableModel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close() // nothing listens here now
	cfg := scenario.Config{Model: "qwen3:8b", URL: "http://" + addr, TimeoutSeconds: 5}
	run, _ := curateCandidate(context.Background(), cfg, "Subject", "c1", []TextEvidence{{EvidenceID: "e1", Text: strings.Repeat("Some collected text about the subject. ", 4)}})
	if run.Status != "FAILED" || !strings.Contains(run.Note, "not reachable") {
		t.Fatalf("status=%s note=%q", run.Status, run.Note)
	}
}
