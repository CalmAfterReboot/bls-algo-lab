// Package uberpacer adapts go.uber.org/ratelimit to leakybucket.Pacer.
//
// Verified against go.uber.org/ratelimit v0.3.1 source: New(rate int,
// opts ...Option) Limiter, Per(per time.Duration) Option, and Limiter.Take()
// time.Time. Take is NOT context-aware: it blocks until the slot even if the
// caller has given up, so this adapter can only check ctx before and after.
// Prefer leakybucket.Bucket when cancellation matters.
package uberpacer

import (
	"context"
	"time"

	"go.uber.org/ratelimit"
)

// Pacer wraps a ratelimit.Limiter.
type Pacer struct{ rl ratelimit.Limiter }

// New returns a pacer allowing rate events per per.
func New(rate int, per time.Duration) *Pacer {
	return &Pacer{rl: ratelimit.New(rate, ratelimit.Per(per))}
}

// Take implements leakybucket.Pacer.
func (p *Pacer) Take(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.rl.Take()
	return ctx.Err()
}
