// Package xrate plugs golang.org/x/time/rate into tokenbucket.Registry.
//
// Verified against golang.org/x/time v0.16.0 source: rate/rate.go
// NewLimiter(r Limit, b int) *Limiter and (*Limiter).AllowN(t time.Time, n int) bool.
// The adapter calls AllowN with the injected clock rather than Allow, which
// reads time.Now directly: that keeps the library build deterministic in tests
// and honours the repo rule that time is a dependency, not a global.
// Use (*rate.Limiter).Wait(ctx) instead when callers should queue.
package xrate

import (
	"time"

	"golang.org/x/time/rate"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket"
)

// Clock is the time source the limiter reads.
type Clock interface{ Now() time.Time }

type limiter struct {
	l   *rate.Limiter
	clk Clock
}

func (x limiter) Allow() bool { return x.l.AllowN(x.clk.Now(), 1) }

// Factory returns a tokenbucket.Factory producing x/time/rate limiters driven by clk.
func Factory(perSecond float64, burst int, clk Clock) tokenbucket.Factory {
	return func() tokenbucket.Limiter {
		return limiter{l: rate.NewLimiter(rate.Limit(perSecond), burst), clk: clk}
	}
}
