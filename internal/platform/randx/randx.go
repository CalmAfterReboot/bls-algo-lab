// Package randx builds injectable, goroutine-safe pseudo-random sources.
//
// math/rand/v2's *rand.Rand is NOT safe for concurrent use, so services that
// share one source across goroutines must wrap it. Algorithms in this
// repository accept small consumer-defined interfaces (IntN, Float64, Uint64)
// rather than calling the package-level math/rand functions, which keeps them
// deterministic under test and free of hidden global state.
//
// None of these sources are suitable for secrets: use crypto/rand for keys,
// tokens and nonces.
package randx

import (
	crand "crypto/rand"
	"math/rand/v2"
	"sync"
)

// Locked serialises access to a *rand.Rand.
type Locked struct {
	mu sync.Mutex
	r  *rand.Rand
}

// NewLocked wraps r. Use NewSeeded for a production source.
func NewLocked(r *rand.Rand) *Locked { return &Locked{r: r} }

// NewSeeded returns a ChaCha8-backed source seeded from the OS CSPRNG,
// wrapped for concurrent use. crypto/rand.Read never returns an error
// from Go 1.24 onwards (it crashes the program instead), so there is no
// error to handle here.
func NewSeeded() *Locked {
	var seed [32]byte
	_, _ = crand.Read(seed[:])
	return NewLocked(rand.New(rand.NewChaCha8(seed)))
}

// NewDeterministic returns a PCG source for reproducible tests and simulations.
func NewDeterministic(seed uint64) *Locked {
	return NewLocked(rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)))
}

// IntN returns a uniform int in [0, n). It panics if n <= 0, like rand.IntN.
func (l *Locked) IntN(n int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.IntN(n)
}

// Int64N returns a uniform int64 in [0, n).
func (l *Locked) Int64N(n int64) int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.Int64N(n)
}

// Float64 returns a uniform float64 in [0.0, 1.0).
func (l *Locked) Float64() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.Float64()
}

// Uint64 returns a uniform uint64.
func (l *Locked) Uint64() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.Uint64()
}
