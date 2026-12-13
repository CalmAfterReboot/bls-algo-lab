//go:build adapters

package main

import (
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/breaker"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/breaker/adapters/gobreakerx"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/lpm"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/lpm/adapters/bartlpm"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket/adapters/xrate"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/tinylfu"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/tinylfu/adapters/otterv2"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom/adapters/bitsandblooms"
)

// go build -tags adapters ./cmd/labserver swaps every port to a vetted
// library: gaissmai/bart, bits-and-blooms/bloom, maypok86/otter,
// sony/gobreaker and x/time/rate. otter and gobreaker read the system clock
// directly, so the injected Clock reaches only the rate limiter in this build
// (x/time/rate takes the time as an argument to AllowN).
const wiring = "adapters"

func newTable() lpm.Table { return bartlpm.New() }

func newIOCSet(n uint64, p float64) (bloom.Set, error) {
	if n < 1 || p <= 0 || p >= 1 {
		return nil, bloom.ErrConfig
	}
	return bitsandblooms.New(uint(n), p), nil
}

func newCache(size int, ttl time.Duration, _ Clock) tinylfu.Cache[string, Profile] {
	return otterv2.New[string, Profile](size, ttl)
}

func newBreaker(_ Clock, isFailure func(error) bool) (breaker.Executor, error) {
	return gobreakerx.New("directory", 5, 10*time.Second, func(err error) bool { return err != nil && !isFailure(err) }), nil
}

func newLimiterFactory(rate float64, burst int, c Clock) (tokenbucket.Factory, error) {
	if rate <= 0 || burst < 1 {
		return nil, tokenbucket.ErrConfig
	}
	return xrate.Factory(rate, burst, c), nil
}
