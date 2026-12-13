// Package bufpool reuses buffers with sync.Pool and bounds queues with a ring
// buffer: the two standard tools for keeping hot paths allocation-free and
// memory flat under load.
//
// sync.Pool keeps per-P free lists, so Get/Put are cheap and the GC can drop
// idle buffers. Two rules: reset a buffer before reuse (a pooled buffer still
// holds the previous request's bytes, which is a cross-tenant data leak if
// any code reads past the new length), and never return huge buffers to the
// pool (one 50 MB upload would pin 50 MB per P). Pool does both, and can zero
// whole buffers that held secrets.
//
// Ring is a fixed-capacity FIFO for telemetry: when the consumer (say a SIEM
// forwarder) stalls, it drops by policy instead of growing until the host is
// OOM-killed. (The ring buffer was a separate draft entry; it is merged here.)
package bufpool

import (
	"bytes"
	"sync"
)

// Pool hands out reset bytes.Buffers.
type Pool struct {
	p      sync.Pool
	maxCap int
	zero   bool
}

// New returns a pool; buffers that grow beyond maxCap are dropped on Put.
// zeroOnPut wipes the full backing array (use for buffers that hold secrets).
func New(initialCap, maxCap int, zeroOnPut bool) *Pool {
	pl := &Pool{maxCap: maxCap, zero: zeroOnPut}
	pl.p.New = func() any { return bytes.NewBuffer(make([]byte, 0, initialCap)) }
	return pl
}

// Get returns an empty buffer.
func (p *Pool) Get() *bytes.Buffer {
	b := p.p.Get().(*bytes.Buffer)
	b.Reset()
	return b
}

// Put returns b to the pool.
func (p *Pool) Put(b *bytes.Buffer) {
	if b.Cap() > p.maxCap {
		return // let the GC reclaim oversized buffers
	}
	if p.zero {
		s := b.Bytes()
		clear(s[:cap(s)])
	}
	b.Reset()
	p.p.Put(b)
}

// Policy decides what a full ring does.
type Policy int

// Policies.
const (
	DropNewest Policy = iota // keep history, refuse new items
	DropOldest               // keep the most recent items
)

// Ring is a goroutine-safe bounded FIFO.
type Ring[T any] struct {
	mu      sync.Mutex
	buf     []T
	head, n int
	policy  Policy
	dropped uint64
}

// NewRing returns a ring of the given capacity.
func NewRing[T any](capacity int, p Policy) *Ring[T] {
	return &Ring[T]{buf: make([]T, max(capacity, 1)), policy: p}
}

// Push adds x and reports whether it was stored.
func (r *Ring[T]) Push(x T) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n == len(r.buf) {
		r.dropped++
		if r.policy == DropNewest {
			return false
		}
		r.buf[r.head] = x
		r.head = (r.head + 1) % len(r.buf)
		return true
	}
	r.buf[(r.head+r.n)%len(r.buf)] = x
	r.n++
	return true
}

// Pop removes the oldest item.
func (r *Ring[T]) Pop() (T, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var zero T
	if r.n == 0 {
		return zero, false
	}
	x := r.buf[r.head]
	r.buf[r.head] = zero
	r.head = (r.head + 1) % len(r.buf)
	r.n--
	return x, true
}

// Stats reports length and drops.
func (r *Ring[T]) Stats() (length int, dropped uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.n, r.dropped
}
