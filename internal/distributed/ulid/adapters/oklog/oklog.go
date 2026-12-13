// Package oklog generates ULIDs with github.com/oklog/ulid/v2.
//
// Verified against oklog/ulid v2.1.2 source: ulid.go:101 New(ms uint64,
// entropy io.Reader) (ULID, error), :445 Timestamp(t time.Time) uint64,
// :577 Monotonic(entropy io.Reader, inc uint64) *MonotonicEntropy. A
// MonotonicEntropy reader is not safe for concurrent use, so the generator
// serialises calls.
package oklog

import (
	"crypto/rand"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Generator wraps oklog/ulid with monotonic entropy.
type Generator struct {
	mu      sync.Mutex
	clock   Clock
	entropy *ulid.MonotonicEntropy
}

// New returns a generator seeded from crypto/rand.
func New(c Clock) *Generator {
	return &Generator{clock: c, entropy: ulid.Monotonic(rand.Reader, 0)}
}

// New returns the next ULID string.
func (g *Generator) New() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	id, err := ulid.New(ulid.Timestamp(g.clock.Now()), g.entropy)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}
