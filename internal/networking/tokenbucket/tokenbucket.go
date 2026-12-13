// Package tokenbucket implements a token-bucket rate limiter and a bounded
// per-key registry suitable for per-tenant or per-IP API throttling.
//
// A bucket refills at Rate tokens per second up to Burst; each request takes a
// token, so short bursts pass while the long-run rate is capped. The
// adapters/xrate package plugs in golang.org/x/time/rate instead of Bucket.
package tokenbucket

import (
	"net/http"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports invalid configuration.
const ErrConfig = Error("tokenbucket: invalid config")

// Clock is the time source a Bucket needs.
type Clock interface{ Now() time.Time }

// Limiter is the port the Registry and middleware consume.
// *Bucket and *golang.org/x/time/rate.Limiter both satisfy it.
type Limiter interface{ Allow() bool }

// Bucket is a goroutine-safe token bucket.
type Bucket struct {
	mu     sync.Mutex
	rate   float64 // tokens per second
	burst  float64
	tokens float64
	last   time.Time
	clock  Clock
}

// NewBucket returns a full bucket.
func NewBucket(ratePerSec float64, burst int, c Clock) (*Bucket, error) {
	if ratePerSec <= 0 || burst < 1 || c == nil {
		return nil, ErrConfig
	}
	return &Bucket{rate: ratePerSec, burst: float64(burst), tokens: float64(burst), last: c.Now(), clock: c}, nil
}

// Allow takes one token if available.
func (b *Bucket) Allow() bool { return b.AllowN(1) }

// AllowN takes n tokens atomically or none.
func (b *Bucket) AllowN(n int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refillLocked()
	if b.tokens < float64(n) {
		return false
	}
	b.tokens -= float64(n)
	return true
}

// Tokens reports the current token count (for metrics and the lab).
func (b *Bucket) Tokens() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refillLocked()
	return b.tokens
}

func (b *Bucket) refillLocked() {
	now := b.clock.Now()
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = min(b.burst, b.tokens+elapsed*b.rate)
	}
	b.last = now
}

// Factory builds one Limiter per key.
type Factory func() Limiter

// RegistryConfig bounds the per-key map. Without MaxKeys and IdleTTL a botnet
// rotating source IPs grows the map until the process is OOM-killed.
type RegistryConfig struct {
	MaxKeys int           // hard cap on tracked keys
	IdleTTL time.Duration // keys unseen for this long are evicted
}

type entry struct {
	lim      Limiter
	lastSeen time.Time
}

// Registry holds one limiter per key with bounded memory.
type Registry struct {
	mu      sync.Mutex
	newLim  Factory
	clock   Clock
	cfg     RegistryConfig
	entries map[string]*entry
}

// NewRegistry validates cfg and returns an empty registry.
func NewRegistry(f Factory, c Clock, cfg RegistryConfig) (*Registry, error) {
	if f == nil || c == nil || cfg.MaxKeys < 1 || cfg.IdleTTL <= 0 {
		return nil, ErrConfig
	}
	return &Registry{newLim: f, clock: c, cfg: cfg, entries: make(map[string]*entry, cfg.MaxKeys)}, nil
}

// Allow applies key's limiter. When the registry is full of active keys it
// fails closed (returns false) rather than growing.
func (r *Registry) Allow(key string) bool {
	r.mu.Lock()
	now := r.clock.Now()
	e, ok := r.entries[key]
	if !ok {
		if len(r.entries) >= r.cfg.MaxKeys {
			r.evictIdleLocked(now)
		}
		if len(r.entries) >= r.cfg.MaxKeys {
			r.mu.Unlock()
			return false
		}
		e = &entry{lim: r.newLim()}
		r.entries[key] = e
	}
	e.lastSeen = now
	lim := e.lim
	r.mu.Unlock()
	return lim.Allow()
}

// Len reports tracked keys.
func (r *Registry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

func (r *Registry) evictIdleLocked(now time.Time) {
	for k, e := range r.entries {
		if now.Sub(e.lastSeen) >= r.cfg.IdleTTL {
			delete(r.entries, k)
		}
	}
}

// KeyFunc derives the limiter key (API key, tenant ID, client IP) from a request.
type KeyFunc func(*http.Request) string

// Middleware returns 429 when the key's limiter refuses the request.
func (r *Registry) Middleware(next http.Handler, key KeyFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !r.Allow(key(req)) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, req)
	})
}
