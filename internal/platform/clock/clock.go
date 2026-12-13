// Package clock provides time sources that callers inject into algorithms.
//
// Consumers never import this package to declare dependencies: each consumer
// declares its own one-method interface (type Clock interface{ Now() time.Time })
// and accepts anything that satisfies it. This package only supplies two
// implementations: System for production and Fake for deterministic tests.
package clock

import (
	"sync"
	"time"
)

// System reads the operating-system wall clock (with monotonic reading).
type System struct{}

// Now returns time.Now().
func (System) Now() time.Time { return time.Now() }

// Fake is a manually advanced clock. It is safe for concurrent use.
type Fake struct {
	mu  sync.Mutex
	now time.Time
}

// NewFake returns a Fake clock starting at start.
func NewFake(start time.Time) *Fake { return &Fake{now: start} }

// Now returns the fake current time.
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Advance moves the clock forward (or backward when d is negative, which is
// how tests simulate NTP stepping the wall clock back).
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	f.now = f.now.Add(d)
	f.mu.Unlock()
}

// Set jumps the clock to t.
func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	f.now = t
	f.mu.Unlock()
}
