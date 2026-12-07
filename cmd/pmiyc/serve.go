package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/scenario"
	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/webui"
)

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	address := fs.String("addr", "127.0.0.1:8787", "loopback address for the local UI")
	root := fs.String("root", ".", "repository root containing web, configs and fixtures")
	model := fs.String("model", "", "installed local Ollama model for report scenario narratives; omit to skip")
	curateModel := fs.String("curate-model", "", "smaller local Ollama model for reading collected pages during a Deep Search; defaults to -model")
	ollama := fs.String("ollama-url", "http://127.0.0.1:11434", "local Ollama origin for narratives")
	narrateTimeout := fs.Int("narrate-timeout", 90, "timeout in seconds per model call (1-300); a report may take longer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("serve does not accept positional arguments")
	}
	resolved, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if err = os.Chdir(resolved); err != nil {
		return err
	}
	app, err := webui.New(webui.Options{Root: resolved, Address: *address, Narrator: scenario.Config{URL: *ollama, Model: *model, TimeoutSeconds: *narrateTimeout}, Curator: scenario.Config{URL: *ollama, Model: *curateModel, TimeoutSeconds: *narrateTimeout}})
	if err != nil {
		return err
	}
	if *model != "" {
		fmt.Printf("Report scenario narratives: local model %s via %s\n", *model, *ollama)
	}
	if *curateModel != "" {
		fmt.Printf("Deep Search curation: local model %s via %s\n", *curateModel, *ollama)
	}
	defer app.Close()
	server := &http.Server{Addr: *address, Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	fmt.Printf("PMIYC UI ready at http://%s\nPublic searches run only after an operator action.\n", *address)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.ListenAndServe() }()
	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		app.Close()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
