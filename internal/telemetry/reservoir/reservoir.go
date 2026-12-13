// Package reservoir keeps a uniform random sample of k items from a stream of
// unknown length (Vitter's Algorithm R).
//
// Keep the first k items. For the i-th item after that (1-based i > k), pick
// j uniformly in [0, i); if j < k, replace slot j. By induction every item
// seen so far is in the sample with probability k/i, in one pass and O(k)
// memory. Sampling "the first k each minute" instead biases towards burst
// starts and misses steady-state and tail behaviour.
package reservoir

import "sync"

// Rand supplies uniform int64s; randx.Locked or *rand.Rand fit.
type Rand interface{ Int64N(n int64) int64 }

// Sampler is a goroutine-safe reservoir.
type Sampler[T any] struct {
	mu    sync.Mutex
	k     int
	seen  int64
	items []T
	rnd   Rand
}

// New returns a reservoir of size k.
func New[T any](k int, r Rand) *Sampler[T] {
	return &Sampler[T]{k: max(k, 1), items: make([]T, 0, max(k, 1)), rnd: r}
}

// Offer considers one stream item.
func (s *Sampler[T]) Offer(x T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen++
	if len(s.items) < s.k {
		s.items = append(s.items, x)
		return
	}
	if j := s.rnd.Int64N(s.seen); j < int64(s.k) {
		s.items[j] = x
	}
}

// Sample returns a copy of the current sample.
func (s *Sampler[T]) Sample() []T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]T(nil), s.items...)
}

// Seen reports how many items were offered.
func (s *Sampler[T]) Seen() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen
}
