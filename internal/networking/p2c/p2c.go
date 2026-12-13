// Package p2c implements "power of two choices" load balancing: sample two
// backends at random and send the request to the less loaded one. With no
// shared state it gets exponentially shorter maximum queues than pure random.
//
// Load alone is a trap: a backend that fails every request in 1 ms always has
// zero in-flight requests and attracts all traffic (a "black hole"). Picker
// therefore ejects a backend after ConsecutiveFailures errors for EjectFor.
package p2c

import (
	"sync/atomic"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports invalid configuration.
	ErrConfig = Error("p2c: invalid config")
	// ErrNoBackend is returned when every backend is ejected.
	ErrNoBackend = Error("p2c: no healthy backend")
)

// Rand supplies uniform integers; *math/rand/v2.Rand behind randx.Locked fits.
type Rand interface{ IntN(n int) int }

// Clock is the time source used for ejection windows.
type Clock interface{ Now() time.Time }

// Backend tracks live load and health for one target.
type Backend[T any] struct {
	Value       T
	inFlight    atomic.Int64
	failures    atomic.Int32
	ejectedTill atomic.Int64 // unix nanos
}

// InFlight reports current outstanding requests.
func (b *Backend[T]) InFlight() int64 { return b.inFlight.Load() }

// Config tunes outlier ejection.
type Config struct {
	ConsecutiveFailures int
	EjectFor            time.Duration
}

// Picker chooses backends. It is safe for concurrent use.
type Picker[T any] struct {
	backends []*Backend[T]
	rnd      Rand
	clock    Clock
	cfg      Config
}

// New wires the dependencies.
func New[T any](values []T, rnd Rand, c Clock, cfg Config) (*Picker[T], error) {
	if len(values) == 0 || rnd == nil || c == nil || cfg.ConsecutiveFailures < 1 || cfg.EjectFor <= 0 {
		return nil, ErrConfig
	}
	p := &Picker[T]{rnd: rnd, clock: c, cfg: cfg}
	for _, v := range values {
		p.backends = append(p.backends, &Backend[T]{Value: v})
	}
	return p, nil
}

// Acquire picks a backend and marks a request in flight. Call release exactly
// once with the request's outcome.
func (p *Picker[T]) Acquire() (b *Backend[T], release func(err error), err error) {
	now := p.clock.Now().UnixNano()
	healthy := make([]*Backend[T], 0, len(p.backends))
	for _, be := range p.backends {
		if be.ejectedTill.Load() <= now {
			healthy = append(healthy, be)
		}
	}
	switch len(healthy) {
	case 0:
		return nil, nil, ErrNoBackend
	case 1:
		b = healthy[0]
	default:
		i := p.rnd.IntN(len(healthy))
		j := p.rnd.IntN(len(healthy) - 1)
		if j >= i {
			j++ // two distinct choices
		}
		b = healthy[i]
		if healthy[j].inFlight.Load() < b.inFlight.Load() {
			b = healthy[j]
		}
	}
	b.inFlight.Add(1)
	var done atomic.Bool
	return b, func(err error) {
		if !done.CompareAndSwap(false, true) {
			return
		}
		b.inFlight.Add(-1)
		if err == nil {
			b.failures.Store(0)
			return
		}
		if int(b.failures.Add(1)) >= p.cfg.ConsecutiveFailures {
			b.ejectedTill.Store(p.clock.Now().Add(p.cfg.EjectFor).UnixNano())
			b.failures.Store(0)
		}
	}, nil
}
