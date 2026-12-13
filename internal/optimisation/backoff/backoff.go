// Package backoff retries failed operations with capped exponential backoff
// and jitter.
//
// Without jitter, every client that failed at the same moment retries at the
// same moments (1 s, 2 s, 4 s…) and knocks a recovering service over again:
// a thundering herd. "Full jitter" (from the AWS Architecture Blog article
// "Exponential Backoff and Jitter") sleeps a uniformly random time in
// [0, min(cap, base·2^attempt)], which spreads retries across the whole
// window. Equal jitter keeps half the delay fixed; decorrelated jitter grows
// from the previous sleep. Note that a ±50% RandomizationFactor (the draft's
// cenkalti/backoff setting) is not full jitter. Permanent errors (4xx,
// validation failures) stop immediately, and every sleep honours ctx.
// adapters/cenkalti wraps github.com/cenkalti/backoff/v7.
package backoff

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Jitter strategy.
type Jitter int

// Strategies.
const (
	Full Jitter = iota
	Equal
	Decorrelated
	None
)

// Rand supplies uniform int64s in [0, n).
type Rand interface{ Int64N(n int64) int64 }

// Sleeper waits for d or until ctx is done.
type Sleeper interface {
	Sleep(ctx context.Context, d time.Duration) error
}

// TimerSleeper is the production Sleeper.
type TimerSleeper struct{}

// Sleep implements Sleeper.
func (TimerSleeper) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Policy configures retries.
type Policy struct {
	Base, Cap   time.Duration
	MaxAttempts int // total attempts including the first
	Jitter      Jitter
}

// Retrier computes delays and runs retries.
type Retrier struct {
	p     Policy
	rnd   Rand
	sleep Sleeper
}

// New wires the dependencies.
func New(p Policy, r Rand, s Sleeper) *Retrier { return &Retrier{p: p, rnd: r, sleep: s} }

func (r *Retrier) rand(n time.Duration) time.Duration {
	if n <= 0 {
		return 0
	}
	return time.Duration(r.rnd.Int64N(int64(n) + 1))
}

// Delay returns the sleep before retry number attempt (0-based); prev is the
// previous delay (used by Decorrelated).
func (r *Retrier) Delay(attempt int, prev time.Duration) time.Duration {
	exp := r.p.Cap
	if attempt < 62 {
		if e := r.p.Base << uint(attempt); e > 0 && e < r.p.Cap {
			exp = e
		}
	}
	switch r.p.Jitter {
	case Full:
		return r.rand(exp)
	case Equal:
		return exp/2 + r.rand(exp/2)
	case Decorrelated:
		hi := max(r.p.Base, prev*3)
		return min(r.p.Cap, r.p.Base+r.rand(hi-r.p.Base))
	}
	return exp
}

type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent marks err as not worth retrying.
func Permanent(err error) error { return permanent{err} }

// Do runs op until it succeeds, returns a permanent error, exhausts
// MaxAttempts, or ctx ends.
func Do[T any](ctx context.Context, r *Retrier, op func(context.Context) (T, error)) (T, error) {
	var zero T
	var prev time.Duration
	var last error
	for attempt := range max(r.p.MaxAttempts, 1) {
		v, err := op(ctx)
		if err == nil {
			return v, nil
		}
		var perm permanent
		if errors.As(err, &perm) {
			return zero, perm.err
		}
		last = err
		if attempt == r.p.MaxAttempts-1 {
			break
		}
		prev = r.Delay(attempt, prev)
		if serr := r.sleep.Sleep(ctx, prev); serr != nil {
			return zero, fmt.Errorf("backoff: %w (last error: %v)", serr, last)
		}
	}
	return zero, fmt.Errorf("backoff: gave up after %d attempts: %w", r.p.MaxAttempts, last)
}
