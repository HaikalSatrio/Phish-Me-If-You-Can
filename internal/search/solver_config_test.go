package search

import (
	"path/filepath"
	"testing"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

// The shipped configuration must load with its solver block, because loading
// rejects unknown fields and a missing struct field is a silent outage.
func TestDefaultConfigurationLoadsSolverBlock(t *testing.T) {
	var cfg Config
	if err := storage.Read(filepath.Join("..", "..", "configs", "collector-default-v3.json"), &cfg); err != nil {
		t.Fatalf("the default configuration no longer loads: %v", err)
	}
	if cfg.Solver == nil {
		t.Fatal("the default configuration lost its solver block")
	}
	if err := cfg.Solver.Validate(); err != nil {
		t.Fatalf("the shipped solver configuration is invalid: %v", err)
	}
	// Off is the default so an existing installation is unchanged by the
	// upgrade: no browser launches until someone asks for one.
	if cfg.Solver.Mode != "off" {
		t.Fatalf("the default solver mode is %q; a shipped default must not launch a browser", cfg.Solver.Mode)
	}
}
