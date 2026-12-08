package captions

import (
	"context"
	"errors"
	"net"
	"strings"
)

// modelErrorNote names why a model call failed, so a run note says "Ollama
// is not running" instead of only that nothing was read.
func modelErrorNote(err error) string {
	if err == nil {
		return ""
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return "The local model server is not reachable; start Ollama (ollama serve) and retry."
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "The local model timed out."
	}
	msg := strings.TrimSpace(err.Error())
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200]) + "…"
	}
	return "Last model error: " + msg
}

// withModelError appends the cause of the last failed batch to a note.
func withModelError(note string, err error) string {
	if cause := modelErrorNote(err); cause != "" {
		return note + " " + cause
	}
	return note
}
