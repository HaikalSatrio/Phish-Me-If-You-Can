package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/domain"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/evidence"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/report"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scenario"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scoring"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/storage"
)

// runReport writes the reviewed case as a self-contained HTML report. With
// -model it also asks a local Ollama model for an assessment-level narrative
// of each open scenario; without it, the report is rules-only.
func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	input := fs.String("input", "", "reviewed case JSON")
	policyPath := fs.String("policy", "configs/experimental-v2.json", "scoring policy")
	out := fs.String("out", "", "new HTML file (never overwrites)")
	demo := fs.Bool("demo", false, "mark the report as a synthetic demo")
	model := fs.String("model", "", "installed local Ollama model for scenario narratives; omit to skip")
	endpoint := fs.String("ollama-url", "http://127.0.0.1:11434", "local Ollama origin")
	timeout := fs.Int("timeout", 90, "timeout in seconds per model call (1-300); the report as a whole may take longer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *input == "" || *out == "" || fs.NArg() != 0 {
		return fmt.Errorf("report requires -input and -out")
	}
	var c domain.Case
	if err := storage.Read(*input, &c); err != nil {
		return err
	}
	c, err := evidence.Normalize(c)
	if err != nil {
		return err
	}
	var p domain.Policy
	if err := storage.Read(*policyPath, &p); err != nil {
		return err
	}
	r, err := scoring.Calculate(c, p)
	if err != nil {
		return err
	}
	in := report.Input{Demo: *demo, Case: c, Report: r, Policy: p, GeneratedAt: time.Now()}
	if *model != "" {
		cfg := scenario.Config{URL: *endpoint, Model: *model, TimeoutSeconds: *timeout}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		narratives, trace := scenario.Narrate(ctx, cfg, in)
		stop()
		in.Narratives, in.NarrativeModel = narratives, *model
		fmt.Printf("Scenario narratives: %s (%d generated, %d dropped, %dms)\n", trace.Status, trace.Generated, trace.Dropped, trace.DurationMS)
		if trace.SelectionMS > 0 || trace.WriteMS > 0 {
			fmt.Printf("  Ranking %dms, writing %dms, %d ranking calls, %d repairs\n", trace.SelectionMS, trace.WriteMS, trace.SelectionCalls, trace.Repairs)
		}
		if trace.Note != "" {
			fmt.Printf("  %s\n", trace.Note)
		}
	}
	var b bytes.Buffer
	if err := report.Render(&b, in); err != nil {
		return err
	}
	if err := storage.WriteNewBytes(*out, b.Bytes()); err != nil {
		return err
	}
	fmt.Printf("Saved exposure report: %s\n", *out)
	return nil
}
