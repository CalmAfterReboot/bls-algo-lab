// Package shardedmap is a concurrent map built from Go's built-in map, which
// since Go 1.24 is a Swiss table: open addressing with groups of slots and a
// control byte per slot, so a probe compares many slots at once.
//
// Two built-in map facts shape this type. First, concurrent writes are a
// fatal runtime error ("concurrent map writes"), not a recoverable panic, so
// every shard has its own RWMutex. Second, maps do not shrink after deletes
// (in the Go 1.24 runtime, map.go still has "TODO: shrink directory?"), so a
// map that once held a million sessions keeps that memory. Compact rebuilds
// shards whose live size fell far below their peak. Shard choice uses
// hash/maphash with a per-instance seed: no global state, and the
// randomisation resists hash-flooding.
package shardedmap

import (
	"hash/maphash"
	"sync"
)

type shard[K comparable, V any] struct {
	mu   sync.RWMutex
	m    map[K]V
	peak int
}

// Map is a goroutine-safe sharded map.
type Map[K comparable, V any] struct {
	seed   maphash.Seed
	shards []shard[K, V]
}

// New returns a map with n shards (rounded up to a power of two), each
// pre-sized for sizeHint/n entries.
func New[K comparable, V any](n, sizeHint int) *Map[K, V] {
	s := 1
	for s < n {
		s <<= 1
	}
	m := &Map[K, V]{seed: maphash.MakeSeed(), shards: make([]shard[K, V], s)}
	for i := range m.shards {
		m.shards[i].m = make(map[K]V, sizeHint/s)
	}
	return m
}

func (m *Map[K, V]) shard(k K) *shard[K, V] {
	return &m.shards[maphash.Comparable(m.seed, k)&uint64(len(m.shards)-1)]
}

// Set stores v for k.
func (m *Map[K, V]) Set(k K, v V) {
	s := m.shard(k)
	s.mu.Lock()
	s.m[k] = v
	s.peak = max(s.peak, len(s.m))
	s.mu.Unlock()
}

// Get loads k.
func (m *Map[K, V]) Get(k K) (V, bool) {
	s := m.shard(k)
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.m[k]
	return v, ok
}

// Delete removes k.
func (m *Map[K, V]) Delete(k K) {
	s := m.shard(k)
	s.mu.Lock()
	delete(s.m, k)
	s.mu.Unlock()
}

// Len counts entries across shards.
func (m *Map[K, V]) Len() int {
	n := 0
	for i := range m.shards {
		s := &m.shards[i]
		s.mu.RLock()
		n += len(s.m)
		s.mu.RUnlock()
	}
	return n
}

// Compact rebuilds every shard whose live size is below 1/ratio of its peak,
// releasing the old backing memory to the GC. It returns shards rebuilt.
func (m *Map[K, V]) Compact(ratio int) int {
	rebuilt := 0
	for i := range m.shards {
		s := &m.shards[i]
		s.mu.Lock()
		if s.peak > 64 && len(s.m)*ratio < s.peak {
			fresh := make(map[K]V, len(s.m))
			for k, v := range s.m {
				fresh[k] = v
			}
			s.m, s.peak = fresh, len(fresh)
			rebuilt++
		}
		s.mu.Unlock()
	}
	return rebuilt
}
