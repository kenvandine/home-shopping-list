// Command home-shopping-list serves a household's shopping list.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kenvandine/home-shopping-list/internal/config"
	"github.com/kenvandine/home-shopping-list/internal/server"
	"github.com/kenvandine/home-shopping-list/internal/store"
	"github.com/kenvandine/home-shopping-list/web"
)

var version = "dev"

const usage = `usage: home-shopping-list <command> [options]

commands:
  serve     serve the list and its API
  version   print the version

options for serve:
  -config FILE   settings file (JSON)
  -data DIR      where to keep the database
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	fl := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	fl.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	// Inside the snap these come from snapd.
	path := fl.String("config", inSnap("SNAP_DATA", "config.json"), "")
	data := fl.String("data", inSnap("SNAP_COMMON", ""), "")
	_ = fl.Parse(os.Args[2:])

	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(*path, *data)
	case "snap-configure":
		err = snapConfigure(*path)
	case "version", "--version":
		fmt.Println(version)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "home-shopping-list:", err)
		os.Exit(1)
	}
}

func inSnap(env, name string) string {
	if d := os.Getenv(env); d != "" {
		return filepath.Join(d, name)
	}
	return ""
}

func serve(path, data string) error {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if data == "" {
		data = "data"
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(data, "list.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{
		Addr: net.JoinHostPort(cfg.Listen, strconv.Itoa(cfg.Port)),
		Handler: (&server.Server{Name: cfg.ListName, Version: version, Store: st, Web: web.FS,
			Log: log, Closing: ctx.Done()}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("serving", "address", srv.Addr, "version", version)

	select {
	case err = <-failed:
	case <-ctx.Done():
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = srv.Shutdown(c)
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// snapConfigure turns snap options into the settings file. The configure hook
// runs it, so an error here makes "snap set" refuse the change.
func snapConfigure(path string) error {
	cfg := config.Default()
	for _, k := range config.Keys {
		out, err := exec.Command("snapctl", "get", k).Output()
		if err != nil {
			return fmt.Errorf("reading option %s: %w", k, err)
		}
		if err := cfg.Set(k, strings.TrimSpace(string(out))); err != nil {
			return err
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	return cfg.Save(path)
}
