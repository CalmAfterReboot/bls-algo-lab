package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/lpm"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/backoff"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/coalesce"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/hmacsig"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom"
)

// Config is the service configuration, filled from flags and environment.
type Config struct {
	Addr              string
	LabDir            string // optional directory holding index.html
	BlocklistFile     string // optional: one CIDR per line, "# comment" allowed
	IOCFile           string // optional: one domain per line
	WebhookSecret     []byte // at least 32 bytes
	RatePerSec        float64
	Burst             int
	UpstreamLatency   time.Duration
	UpstreamFailEvery int64
}

const maxListBytes = 10 << 20 // refuse list files over 10 MiB

// readLines reads a bounded, line-oriented list file.
func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(io.LimitReader(f, maxListBytes+1))
	n := 0
	for sc.Scan() {
		n += len(sc.Bytes()) + 1
		if n > maxListBytes {
			return nil, fmt.Errorf("%s: larger than %d bytes", path, maxListBytes)
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out, sc.Err()
}

// setConfirmer is the exact-match source of truth behind the Bloom filter.
// In production it is a database or threat-intel API lookup.
type setConfirmer map[string]struct{}

func (s setConfirmer) Contains(_ context.Context, item string) (bool, error) {
	_, ok := s[item]
	return ok, nil
}

// build is the composition root shared by both wirings. The functions
// newTable, newIOCSet, newCache, newBreaker and newLimiterFactory, and the
// constant wiring, come from wire_default.go or wire_adapters.go.
func build(cfg Config, log *slog.Logger, clk Clock, rnd backoff.Rand) (Deps, *memDirectory, error) {
	var d Deps
	bl, err := lpm.NewBlocklist(newTable())
	if err != nil {
		return d, nil, err
	}
	cidrs := []string{"198.51.100.0/24", "2001:db8:bad::/48"} // documentation ranges (RFC 5737, RFC 3849)
	if cfg.BlocklistFile != "" {
		if cidrs, err = readLines(cfg.BlocklistFile); err != nil {
			return d, nil, err
		}
	}
	for _, c := range cidrs {
		if err := bl.Block(c, "blocklist"); err != nil {
			return d, nil, err
		}
	}

	domains := []string{"malware.example", "c2.example", "phish.example"} // RFC 2606 names
	if cfg.IOCFile != "" {
		if domains, err = readLines(cfg.IOCFile); err != nil {
			return d, nil, err
		}
	}
	set, err := newIOCSet(uint64(max(len(domains), 1000)), 0.001)
	if err != nil {
		return d, nil, err
	}
	exact := setConfirmer{}
	for _, dom := range domains {
		dom = strings.TrimSuffix(strings.ToLower(dom), ".")
		set.Add([]byte(dom))
		exact[dom] = struct{}{}
	}

	hooks, err := hmacsig.NewVerifier(hmacsig.Config{
		Secret: cfg.WebhookSecret, Tolerance: 5 * time.Minute, MaxReplays: 100_000, MaxBody: 1 << 20,
	}, clk)
	if err != nil {
		return d, nil, fmt.Errorf("webhook verifier (secret must be >= 32 bytes): %w", err)
	}

	factory, err := newLimiterFactory(cfg.RatePerSec, cfg.Burst, clk)
	if err != nil {
		return d, nil, err
	}
	limits, err := tokenbucket.NewRegistry(factory, clk, tokenbucket.RegistryConfig{MaxKeys: 100_000, IdleTTL: 10 * time.Minute})
	if err != nil {
		return d, nil, err
	}

	// A missing profile is a correct answer, not an upstream failure.
	isFailure := func(err error) bool {
		return err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, context.Canceled)
	}
	br, err := newBreaker(clk, isFailure)
	if err != nil {
		return d, nil, err
	}
	dir := newMemDirectory(clk, cfg.UpstreamLatency, cfg.UpstreamFailEvery)

	d = Deps{
		Log:       log,
		Blocklist: bl,
		ClientIP:  lpm.RemoteAddrIP, // never trusts X-Forwarded-For
		IOC:       bloom.NewChecker(set, exact),
		Webhooks:  hooks,
		Limits:    limits,
		Profiles:  dir,
		Cache:     newCache(10_000, 5*time.Minute, clk),
		Breaker:   br,
		Retry: backoff.New(backoff.Policy{
			Base: 50 * time.Millisecond, Cap: 2 * time.Second, MaxAttempts: 4, Jitter: backoff.Full,
		}, rnd, backoff.TimerSleeper{}),
		Flights: coalesce.New[string, Profile](10 * time.Second),
		Wiring:  wiring,
	}
	if cfg.LabDir != "" {
		root, err := os.OpenRoot(cfg.LabDir) // no escaping the directory via ../ or symlinks
		if err != nil {
			return d, nil, err
		}
		d.LabFS = root.FS()
	}
	return d, dir, nil
}
