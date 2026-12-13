// Package leakybucket implements a leaky-bucket pacer: work leaves at a strictly
// constant rate no matter how bursty arrivals are. Use it to pace bulk calls to
// an API that bans bursts (for example Microsoft Graph sync jobs).
//
// Unlike go.uber.org/ratelimit's Take (which blocks without a context), Take
// here is cancellable, and MaxQueueDelay bounds how far ahead callers may queue,
// so an upstream stall cannot grow an unbounded backlog.
package leakybucket

import (
	"context"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports invalid configuration.
	ErrConfig = Error("leakybucket: invalid config")
	// ErrQueueFull is returned when waiting would exceed MaxQueueDelay.
	ErrQueueFull = Error("leakybucket: queue full")
)

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Sleeper waits for d or until ctx is done.
type Sleeper interface {
	Sleep(ctx context.Context, d time.Duration) error
}

// TimerSleeper is the production Sleeper.
type TimerSleeper struct{}

// Sleep blocks for d unless ctx ends first.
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

// Pacer is the port callers depend on; the uberpacer adapter also satisfies it.
type Pacer interface {
	Take(ctx context.Context) error
}

// Config sets the outflow rate and the queue bound.
type Config struct {
	Rate          int           // events per Per
	Per           time.Duration // usually time.Second
	MaxQueueDelay time.Duration // reject callers that would wait longer
}

// Bucket is a goroutine-safe leaky-bucket pacer.
type Bucket struct {
	mu       sync.Mutex
	interval time.Duration
	maxDelay time.Duration
	next     time.Time
	clock    Clock
	sleep    Sleeper
}

// New validates cfg.
func New(cfg Config, c Clock, s Sleeper) (*Bucket, error) {
	if cfg.Rate < 1 || cfg.Per <= 0 || cfg.MaxQueueDelay <= 0 || c == nil || s == nil {
		return nil, ErrConfig
	}
	return &Bucket{interval: cfg.Per / time.Duration(cfg.Rate), maxDelay: cfg.MaxQueueDelay, clock: c, sleep: s}, nil
}

// Take reserves the next slot and waits for it.
func (b *Bucket) Take(ctx context.Context) error {
	b.mu.Lock()
	now := b.clock.Now()
	if b.next.Before(now) {
		b.next = now // idle time does not bank credit: strict pacing
	}
	wait := b.next.Sub(now)
	if wait > b.maxDelay {
		b.mu.Unlock()
		return ErrQueueFull
	}
	b.next = b.next.Add(b.interval)
	b.mu.Unlock()
	if wait == 0 {
		return ctx.Err()
	}
	return b.sleep.Sleep(ctx, wait)
}
