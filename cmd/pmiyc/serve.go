package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/HaikalSatrio/Phish-Me-If-You-Can/internal/webui"
)

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	address := fs.String("addr", "127.0.0.1:8787", "loopback address for the local UI")
	root := fs.String("root", ".", "repository root containing web, configs and fixtures")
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
	app, err := webui.New(webui.Options{Root: resolved, Address: *address})
	if err != nil {
		return err
	}
	defer app.Close()
	server := &http.Server{Addr: *address, Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	fmt.Printf("PMIYC UI ready at http://%s\nPublic searches run only after an operator action.\n", *address)
	return server.ListenAndServe()
}
