// Command labserver is the realistic caller for the reference packages: a
// small HTTP service that wires several of them together the way a
// production service would.
//
//	GET  /healthz                 liveness, and which wiring is compiled in
//	GET  /v1/ioc/check?ip=        LPM trie blocklist lookup
//	GET  /v1/ioc/check?domain=    Bloom filter screen + exact confirm
//	POST /hooks                   HMAC-signed webhook (t=,v1= header, replay cache)
//	GET  /v1/profile/{id}         cache -> singleflight -> jittered retry -> breaker -> upstream
//	GET  /lab/                    the offline lab (with -lab ./lab)
//
// Every request passes an IP blocklist (403) and a per-client token bucket
// (429). The webhook secret is read from an environment variable, never a
// flag, so it does not appear in the process list. The listener defaults to
// loopback.
//
//	LAB_WEBHOOK_SECRET=$(openssl rand -hex 32) go run ./cmd/labserver -lab ./lab
//	go run -tags adapters ./cmd/labserver    # library-backed wiring
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stderr, nil); err != nil {
		fmt.Fprintln(os.Stderr, "labserver:", err)
		os.Exit(1)
	}
}

// run parses flags, wires dependencies and serves until ctx is done. ready,
// if non-nil, receives the bound address (tests use it with -addr 127.0.0.1:0).
func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer, ready chan<- string) error {
	fs := flag.NewFlagSet("labserver", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfg := Config{}
	fs.StringVar(&cfg.Addr, "addr", "127.0.0.1:8080", "listen address (loopback by default)")
	fs.StringVar(&cfg.LabDir, "lab", "", "directory containing the lab's index.html, served at /lab/")
	fs.StringVar(&cfg.BlocklistFile, "blocklist", "", "file of CIDRs to block (one per line)")
	fs.StringVar(&cfg.IOCFile, "iocs", "", "file of malicious domains (one per line)")
	fs.Float64Var(&cfg.RatePerSec, "rate", 20, "per-client requests per second")
	fs.IntVar(&cfg.Burst, "burst", 40, "per-client burst")
	fs.DurationVar(&cfg.UpstreamLatency, "upstream-latency", 80*time.Millisecond, "simulated directory latency")
	fs.Int64Var(&cfg.UpstreamFailEvery, "upstream-fail-every", 7, "every Nth directory call fails (0 = never)")
	secretEnv := fs.String("webhook-secret-env", "LAB_WEBHOOK_SECRET", "environment variable holding the webhook secret")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg.WebhookSecret = []byte(getenv(*secretEnv))
	if len(cfg.WebhookSecret) < 32 {
		return fmt.Errorf("set %s to at least 32 bytes (for example: openssl rand -hex 32)", *secretEnv)
	}

	log := slog.New(slog.NewJSONHandler(stderr, nil))
	deps, _, err := build(cfg, log, clock.System{}, randx.NewSeeded())
	if err != nil {
		return err
	}
	srv, err := NewServer(deps)
	if err != nil {
		return err
	}
	hs := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second, // slowloris
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	log.Info("listening", "addr", ln.Addr().String(), "wiring", wiring)
	if ready != nil {
		ready <- ln.Addr().String()
	}
	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := hs.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("stopped")
	return nil
}
