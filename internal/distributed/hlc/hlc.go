// Package hlc implements Hybrid Logical Clocks (Kulkarni et al., 2014) and,
// for comparison, vector clocks.
//
// An HLC timestamp is (wall, logical). It stays close to physical time but
// never goes backwards, even when NTP steps the wall clock back, and it
// respects causality: if event a happened before b (same node, or a message
// from a to b), then ts(a) < ts(b). Rules:
//   - send/local: l' = max(l, pt); c = c+1 if l' == l, else 0
//   - receive (lm, cm): l' = max(l, lm, pt); c from whichever terms tied
//
// A remote timestamp far ahead of local physical time is rejected
// (ErrClockOffset): accepting it would drag every clock in the cluster
// forward. HLC orders events totally but cannot tell "concurrent" from
// "ordered"; VectorClock can, at O(nodes) size.
package hlc

import (
	"fmt"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrClockOffset rejects remote timestamps beyond MaxOffset in the future.
const ErrClockOffset = Error("hlc: remote clock too far ahead")

// Timestamp is a hybrid timestamp.
type Timestamp struct {
	Wall    int64 // unix nanoseconds
	Logical int32
}

// Compare returns -1, 0 or +1.
func (a Timestamp) Compare(b Timestamp) int {
	switch {
	case a.Wall < b.Wall || (a.Wall == b.Wall && a.Logical < b.Logical):
		return -1
	case a == b:
		return 0
	}
	return 1
}

func (a Timestamp) String() string { return fmt.Sprintf("%d.%d", a.Wall, a.Logical) }

// Physical is the wall-clock source.
type Physical interface{ Now() time.Time }

// Clock is a goroutine-safe HLC.
type Clock struct {
	mu        sync.Mutex
	pt        Physical
	maxOffset time.Duration
	last      Timestamp
}

// New wires the physical clock and the maximum tolerated skew.
func New(pt Physical, maxOffset time.Duration) *Clock { return &Clock{pt: pt, maxOffset: maxOffset} }

// Now stamps a local or send event.
func (c *Clock) Now() Timestamp {
	c.mu.Lock()
	defer c.mu.Unlock()
	pt := c.pt.Now().UnixNano()
	if pt > c.last.Wall {
		c.last = Timestamp{Wall: pt}
	} else {
		c.last.Logical++
	}
	return c.last
}

// Update merges a received timestamp and returns the receive event's stamp.
func (c *Clock) Update(m Timestamp) (Timestamp, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	pt := c.pt.Now().UnixNano()
	if c.maxOffset > 0 && m.Wall-pt > int64(c.maxOffset) {
		return c.last, fmt.Errorf("%w: %v ahead", ErrClockOffset, time.Duration(m.Wall-pt))
	}
	l := max(c.last.Wall, m.Wall, pt)
	switch {
	case l == c.last.Wall && l == m.Wall:
		c.last.Logical = max(c.last.Logical, m.Logical) + 1
	case l == c.last.Wall:
		c.last.Logical++
	case l == m.Wall:
		c.last.Logical = m.Logical + 1
	default:
		c.last.Logical = 0
	}
	c.last.Wall = l
	return c.last, nil
}

// Order is the result of comparing vector clocks.
type Order int

// Orders.
const (
	Equal Order = iota
	Before
	After
	Concurrent
)

// VectorClock maps node -> counter.
type VectorClock map[string]uint64

// Tick increments node's entry.
func (v VectorClock) Tick(node string) { v[node]++ }

// Merge takes the element-wise maximum.
func (v VectorClock) Merge(o VectorClock) {
	for k, n := range o {
		v[k] = max(v[k], n)
	}
}

// Compare orders v relative to o.
func (v VectorClock) Compare(o VectorClock) Order {
	less, more := false, false
	keys := map[string]bool{}
	for k := range v {
		keys[k] = true
	}
	for k := range o {
		keys[k] = true
	}
	for k := range keys {
		switch {
		case v[k] < o[k]:
			less = true
		case v[k] > o[k]:
			more = true
		}
	}
	switch {
	case less && more:
		return Concurrent
	case less:
		return Before
	case more:
		return After
	}
	return Equal
}
