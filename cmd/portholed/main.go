// Command portholed serves the porthole API and UI and supervises sing-box.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/codecube01/porthole/internal/api"
	"github.com/codecube01/porthole/internal/health"
	"github.com/codecube01/porthole/internal/redact"
	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
	"github.com/codecube01/porthole/internal/subs"
)

var _ api.Core = (*singbox.Supervisor)(nil)

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	if err := run(); err != nil {
		log.Fatalf("portholed: %v", err)
	}
}

func run() error {
	dataDir := getenv("PORTHOLE_DATA", "/data")
	bin := getenv("PORTHOLE_SINGBOX", "/usr/local/bin/sing-box")
	pr, err := state.ParsePortRange(getenv("PORTHOLE_PORT_RANGE", "1080-1099"))
	if err != nil {
		return err
	}
	uiPort, err := strconv.Atoi(getenv("PORTHOLE_UI_PORT", "2080"))
	if err != nil || uiPort < 1 || uiPort > 65535 {
		return fmt.Errorf("PORTHOLE_UI_PORT: invalid")
	}

	red := redact.New()
	sup := &singbox.Supervisor{Bin: bin, ConfigPath: filepath.Join(dataDir, "sing-box.json"), Redact: red}
	logf := func(format string, args ...any) {
		log.Print(red.String(fmt.Sprintf(format, args...)))
		sup.Logf(format, args...) // redacted, into the shared ring
	}

	srv, err := api.New(api.Config{UIPort: uiPort, Ports: pr, DataDir: dataDir},
		state.NewStore(filepath.Join(dataDir, "state.json")), sup, &health.Checker{}, red, subs.HTTPFetcher)
	if err != nil {
		return err
	}
	srv.Logf = logf
	sup.OnRollback = srv.CoreRolledBack

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := srv.Bootstrap(); err != nil {
		logf("initial config not applied: %v", err)
	}
	go sup.Run(ctx)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		srv.CheckAll(ctx)
		t := time.NewTicker(60 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				srv.CheckAll(ctx)
			}
		}
	}()
	go func() {
		defer wg.Done()
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			srv.RefreshDue(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	hs := &http.Server{
		Addr:              fmt.Sprintf("0.0.0.0:%d", uiPort),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	logf("listening on %s", hs.Addr)

	select {
	case err := <-errc:
		stop()
		wg.Wait()
		sup.Stop()
		return err
	case <-ctx.Done():
	}
	logf("shutting down")
	sc, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := hs.Shutdown(sc); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logf("http shutdown: %v", err)
	}
	wg.Wait() // in-flight refresh/mutate finish (ctx is cancelled, fetches abort without persisting)
	sup.Stop()
	return nil
}
