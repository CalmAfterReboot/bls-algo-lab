//go:build !adapters

package main

import (
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/breaker"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/lpm"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/tinylfu"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom"
)

// The default build uses only the in-repo, stdlib-only implementations.
// Build with -tags adapters to swap in the vetted libraries instead; nothing
// outside this file and wire_adapters.go changes.
const wiring = "stdlib"

func newTable() lpm.Table { return lpm.NewTrie() }

func newIOCSet(n uint64, p float64) (bloom.Set, error) { return bloom.NewWithEstimates(n, p) }

func newCache(size int, ttl time.Duration, c Clock) tinylfu.Cache[string, Profile] {
	return tinylfu.New[string, Profile](size, ttl, c)
}

func newBreaker(c Clock, isFailure func(error) bool) (breaker.Executor, error) {
	return breaker.New(breaker.Config{
		FailureThreshold: 5, OpenTimeout: 10 * time.Second, HalfOpenProbes: 1, IsFailure: isFailure,
	}, c)
}

func newLimiterFactory(rate float64, burst int, c Clock) (tokenbucket.Factory, error) {
	if _, err := tokenbucket.NewBucket(rate, burst, c); err != nil {
		return nil, err // validate once, fail closed at start-up
	}
	return func() tokenbucket.Limiter {
		b, _ := tokenbucket.NewBucket(rate, burst, c)
		return b
	}, nil
}
