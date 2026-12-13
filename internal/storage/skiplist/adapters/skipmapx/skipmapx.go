// Package skipmapx exposes github.com/zhangyunhao116/skipmap, a lock-free
// concurrent skip-list map, behind a small ordered-map interface.
//
// Verified against skipmap v0.10.1 source: skipmap.go:30
// New[keyT ordered, valueT any]() *OrderedMap[keyT, valueT] plus Store,
// Load, Delete and Range methods on the generated types. Note the last
// release is from 2022-10-24, so weigh maintenance before adopting it.
package skipmapx

import (
	"cmp"

	"github.com/zhangyunhao116/skipmap"
)

// Map is an ordered concurrent map.
type Map[K cmp.Ordered, V any] struct{ m *skipmap.OrderedMap[K, V] }

// New returns an empty map.
func New[K cmp.Ordered, V any]() *Map[K, V] { return &Map[K, V]{m: skipmap.New[K, V]()} }

// Set stores a value.
func (s *Map[K, V]) Set(k K, v V) { s.m.Store(k, v) }

// Get loads a value.
func (s *Map[K, V]) Get(k K) (V, bool) { return s.m.Load(k) }

// All iterates in key order.
func (s *Map[K, V]) All(fn func(K, V) bool) { s.m.Range(fn) }
