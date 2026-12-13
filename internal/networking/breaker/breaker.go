// Package breaker implements a circuit breaker: Closed -> Open after
// FailureThreshold consecutive failures, Open -> HalfOpen after OpenTimeout,
// and HalfOpen -> Closed after HalfOpenProbes successes (or back to Open on
// any failure). While Open, calls fail fast with ErrOpen so a struggling
// dependency gets room to recover and callers keep their worker threads.
//
// IsFailure decides what counts. Counting client errors (401/404) lets one
// abusive user trip the breaker for everyone, so exclude them. The
// adapters/gobreakerx package provides the same Executor via
// github.com/sony/gobreaker/v2 (IsExcluded hook).
package breaker

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrOpen is returned without calling fn while the breaker is open.
	ErrOpen = Error("breaker: open")
	// ErrConfig reports invalid configuration.
	ErrConfig = Error("breaker: invalid config")
)

// State of the breaker.
type State int

// States.
const (
	Closed State = iota
	Open
	HalfOpen
)

func (s State) String() string { return [...]string{"closed", "open", "half-open"}[s] }

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Executor is the port services depend on.
type Executor interface {
	Do(ctx context.Context, fn func(context.Context) error) error
}

// Config tunes the state machine.
type Config struct {
	FailureThreshold int
	OpenTimeout      time.Duration
	HalfOpenProbes   int
	IsFailure        func(error) bool // nil: every non-nil error except context cancellation
	OnStateChange    func(from, to State)
}

// Breaker is a goroutine-safe circuit breaker.
type Breaker struct {
	mu        sync.Mutex
	cfg       Config
	clock     Clock
	state     State
	failures  int
	successes int
	probes    int
	openedAt  time.Time
}

// New validates cfg.
func New(cfg Config, c Clock) (*Breaker, error) {
	if cfg.FailureThreshold < 1 || cfg.OpenTimeout <= 0 || cfg.HalfOpenProbes < 1 || c == nil {
		return nil, ErrConfig
	}
	if cfg.IsFailure == nil {
		cfg.IsFailure = func(err error) bool { return err != nil && !errors.Is(err, context.Canceled) }
	}
	return &Breaker{cfg: cfg, clock: c}, nil
}

// State reports the current state, applying the Open -> HalfOpen timeout.
func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tickLocked()
	return b.state
}

// Do runs fn unless the breaker is open.
func (b *Breaker) Do(ctx context.Context, fn func(context.Context) error) error {
	if err := b.before(); err != nil {
		return err
	}
	err := fn(ctx)
	b.after(b.cfg.IsFailure(err))
	return err
}

func (b *Breaker) before() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tickLocked()
	switch b.state {
	case Open:
		return ErrOpen
	case HalfOpen:
		if b.probes >= b.cfg.HalfOpenProbes {
			return ErrOpen
		}
		b.probes++
	}
	return nil
}

func (b *Breaker) after(failed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case Closed:
		if !failed {
			b.failures = 0
			return
		}
		if b.failures++; b.failures >= b.cfg.FailureThreshold {
			b.setLocked(Open)
		}
	case HalfOpen:
		if failed {
			b.setLocked(Open)
			return
		}
		if b.successes++; b.successes >= b.cfg.HalfOpenProbes {
			b.setLocked(Closed)
		}
	}
}

func (b *Breaker) tickLocked() {
	if b.state == Open && b.clock.Now().Sub(b.openedAt) >= b.cfg.OpenTimeout {
		b.setLocked(HalfOpen)
	}
}

func (b *Breaker) setLocked(to State) {
	from := b.state
	b.state, b.failures, b.successes, b.probes = to, 0, 0, 0
	if to == Open {
		b.openedAt = b.clock.Now()
	}
	if b.cfg.OnStateChange != nil && from != to {
		b.cfg.OnStateChange(from, to)
	}
}
