// Package gcra implements the Generic Cell Rate Algorithm, a token-bucket
// equivalent that stores one timestamp per key: the theoretical arrival time
// (TAT) of the next request.
//
// With emission interval T = Period/Limit and burst B, a request at time t is
// allowed when t >= max(TAT, t) + T - B*T; the new TAT is max(TAT, t) + T.
// Because state is a single value, GCRA is easy to make atomic in a shared
// store, and it returns an exact Retry-After.
package gcra

import (
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports invalid configuration.
const ErrConfig = Error("gcra: invalid config")

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Config defines Limit requests per Period with up to Burst back-to-back.
type Config struct {
	Limit   int
	Period  time.Duration
	Burst   int
	MaxKeys int
}

// Decision is the outcome of one request.
type Decision struct {
	Allowed    bool
	Remaining  int           // requests still allowed back-to-back
	RetryAfter time.Duration // zero when allowed
}

// Limiter is a goroutine-safe in-memory GCRA limiter.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	tol      time.Duration // B*T
	maxKeys  int
	clock    Clock
	tat      map[string]time.Time
}

// New validates cfg.
func New(cfg Config, c Clock) (*Limiter, error) {
	if cfg.Limit < 1 || cfg.Period <= 0 || cfg.Burst < 1 || cfg.MaxKeys < 1 || c == nil {
		return nil, ErrConfig
	}
	t := cfg.Period / time.Duration(cfg.Limit)
	if t <= 0 {
		return nil, ErrConfig
	}
	return &Limiter{interval: t, tol: t * time.Duration(cfg.Burst), maxKeys: cfg.MaxKeys, clock: c, tat: make(map[string]time.Time)}, nil
}

// Allow evaluates one request for key.
func (l *Limiter) Allow(key string) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	tat, ok := l.tat[key]
	if !ok && len(l.tat) >= l.maxKeys {
		l.evictLocked(now)
		if len(l.tat) >= l.maxKeys {
			return Decision{RetryAfter: l.interval}
		}
	}
	if tat.Before(now) {
		tat = now
	}
	newTAT := tat.Add(l.interval)
	allowAt := newTAT.Add(-l.tol)
	if now.Before(allowAt) {
		return Decision{RetryAfter: allowAt.Sub(now)}
	}
	l.tat[key] = newTAT
	return Decision{Allowed: true, Remaining: int((l.tol - newTAT.Sub(now)) / l.interval)}
}

// evictLocked drops keys whose TAT is in the past: they are back to full burst,
// so forgetting them changes no decision.
func (l *Limiter) evictLocked(now time.Time) {
	for k, t := range l.tat {
		if !t.After(now) {
			delete(l.tat, k)
		}
	}
}
