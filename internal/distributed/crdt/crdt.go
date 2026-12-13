// Package crdt implements state-based conflict-free replicated data types
// (Shapiro et al., 2011): G-Counter, PN-Counter and an observed-remove set.
//
// Each type's Merge is commutative, associative and idempotent, so replicas
// that exchange state in any order, any number of times, converge to the same
// value without locks or a leader. A G-Counter keeps one slot per replica and
// merges by element-wise max; a PN-Counter is two G-Counters (increments and
// decrements). The OR-Set tags every add with a unique ID, and a remove
// tombstones only the tags it has seen, so a concurrent add wins.
//
// CRDTs guarantee convergence, not invariants: they cannot enforce "unique
// username" or "balance >= 0" across replicas. Use consensus for those.
package crdt

import "maps"

// GCounter is a grow-only counter. Not goroutine-safe; guard per replica.
type GCounter map[string]uint64

// Inc adds n for replica.
func (g GCounter) Inc(replica string, n uint64) { g[replica] += n }

// Value sums all replicas.
func (g GCounter) Value() uint64 {
	var s uint64
	for _, v := range g {
		s += v
	}
	return s
}

// Merge folds other into g.
func (g GCounter) Merge(other GCounter) {
	for k, v := range other {
		g[k] = max(g[k], v)
	}
}

// PNCounter supports increments and decrements.
type PNCounter struct{ P, N GCounter }

// NewPNCounter returns a zero counter.
func NewPNCounter() *PNCounter { return &PNCounter{P: GCounter{}, N: GCounter{}} }

// Add applies delta for replica.
func (c *PNCounter) Add(replica string, delta int64) {
	if delta >= 0 {
		c.P.Inc(replica, uint64(delta))
	} else {
		c.N.Inc(replica, uint64(-delta))
	}
}

// Value is increments minus decrements.
func (c *PNCounter) Value() int64 { return int64(c.P.Value()) - int64(c.N.Value()) }

// Merge folds other into c.
func (c *PNCounter) Merge(o *PNCounter) { c.P.Merge(o.P); c.N.Merge(o.N) }

// Tag uniquely identifies one add operation.
type Tag struct {
	Replica string
	Seq     uint64
}

// ORSet is an observed-remove set for one replica.
type ORSet[T comparable] struct {
	replica string
	seq     uint64
	adds    map[T]map[Tag]bool
	tombs   map[Tag]bool
}

// NewORSet returns an empty set owned by replica.
func NewORSet[T comparable](replica string) *ORSet[T] {
	return &ORSet[T]{replica: replica, adds: map[T]map[Tag]bool{}, tombs: map[Tag]bool{}}
}

// Add inserts v with a fresh tag.
func (s *ORSet[T]) Add(v T) {
	s.seq++
	if s.adds[v] == nil {
		s.adds[v] = map[Tag]bool{}
	}
	s.adds[v][Tag{s.replica, s.seq}] = true
}

// Remove tombstones every tag of v observed so far.
func (s *ORSet[T]) Remove(v T) {
	for t := range s.adds[v] {
		s.tombs[t] = true
	}
}

// Contains reports whether v has a live tag.
func (s *ORSet[T]) Contains(v T) bool {
	for t := range s.adds[v] {
		if !s.tombs[t] {
			return true
		}
	}
	return false
}

// Merge unions adds and tombstones.
func (s *ORSet[T]) Merge(o *ORSet[T]) {
	for v, tags := range o.adds {
		if s.adds[v] == nil {
			s.adds[v] = map[Tag]bool{}
		}
		maps.Copy(s.adds[v], tags)
	}
	maps.Copy(s.tombs, o.tombs)
}
