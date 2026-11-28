package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidSearchCluesFailBeforeSnapshotOrNetwork(t *testing.T) {
	for _, flags := range [][]string{
		{"-email", "invalid"}, {"-organization", "Orbit Labs"},
		{"-email", "mira@example.org", "-source", "github"},
		{"-name", "Mira", "-source", "url", "-url", "https://mira.example/", "-discover-accounts"},
	} {
		out := filepath.Join(t.TempDir(), "result.json")
		args := append([]string{"-config", "../../configs/collector-v1.json", "-out", out}, flags...)
		if err := runSearch(args); err == nil {
			t.Fatalf("unsupported search accepted: %v", flags)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("invalid search wrote a snapshot")
		}
	}
	var values organizationFlags
	if err := values.Set("Orbit Labs"); err != nil {
		t.Fatal(err)
	}
	if err := values.Set(strings.Repeat("x", 151)); err == nil || len(values) != 1 {
		t.Fatal("invalid organization corrupted previous clues")
	}
}
