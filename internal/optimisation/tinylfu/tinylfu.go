// Package tinylfu is a scan-resistant bounded cache using the W-TinyLFU
// policy (Einziger, Friedman & Manes, 2017), the design behind Caffeine and
// maypok86/otter v2.
//
// New entries land in a small LRU "window" (1% of capacity). When the window
// overflows, its oldest entry becomes a candidate for the main SLRU area
// (probation 20%, protected 80%). If main is full, the candidate is admitted
// only if a frequency sketch says it has been requested more often than the
// probation victim it would replace. One-hit wonders, such as a nightly
// export reading 500k cold rows, never displace the hot set the way they do
// in a plain LRU. The sketch keeps 4-bit counters and halves them every
// 10×capacity increments, so popularity ages out. adapters/otterv2 provides
// github.com/maypok86/otter/v2 behind the same Cache port.
package tinylfu

import (
	"container/list"
	"hash/maphash"
	"sync"
	"time"
)

// Cache is the port services depend on.
type Cache[K comparable, V any] interface {
	Get(key K) (V, bool)
	Set(key K, value V)
}

// Clock drives TTL expiry.
type Clock interface{ Now() time.Time }

type sketch struct {
	seed      maphash.Seed
	rows      [4][]uint8
	mask      uint64
	additions int
	resetAt   int
}

func newSketch(capacity int) *sketch {
	w := 16
	for w < capacity {
		w <<= 1
	}
	s := &sketch{seed: maphash.MakeSeed(), mask: uint64(w - 1), resetAt: 10 * max(capacity, 1)}
	for i := range s.rows {
		s.rows[i] = make([]uint8, w)
	}
	return s
}

func (s *sketch) idx(h uint64, i int) uint64 {
	return (h + uint64(i)*(h>>32|1)) & s.mask
}

func (s *sketch) add(h uint64) {
	for i := range s.rows {
		if c := &s.rows[i][s.idx(h, i)]; *c < 15 {
			*c++
		}
	}
	if s.additions++; s.additions >= s.resetAt {
		for i := range s.rows {
			for j := range s.rows[i] {
				s.rows[i][j] >>= 1
			}
		}
		s.additions /= 2
	}
}

func (s *sketch) freq(h uint64) uint8 {
	f := uint8(15)
	for i := range s.rows {
		f = min(f, s.rows[i][s.idx(h, i)])
	}
	return f
}

const (
	window = iota
	probation
	protected
)

type entry[K comparable, V any] struct {
	key     K
	val     V
	seg     int
	expires time.Time
}

// TinyLFU is a goroutine-safe W-TinyLFU cache.
type TinyLFU[K comparable, V any] struct {
	mu                     sync.Mutex
	clock                  Clock
	ttl                    time.Duration
	sk                     *sketch
	items                  map[K]*list.Element
	lists                  [3]*list.List
	caps                   [3]int
	hits, misses, rejected int
}

// New returns a cache holding at most capacity entries; ttl <= 0 disables expiry.
func New[K comparable, V any](capacity int, ttl time.Duration, c Clock) *TinyLFU[K, V] {
	capacity = max(capacity, 3)
	win := max(1, capacity/100)
	main := capacity - win
	prob := max(1, main/5)
	t := &TinyLFU[K, V]{clock: c, ttl: ttl, sk: newSketch(capacity), items: map[K]*list.Element{}, caps: [3]int{win, prob, main - prob}}
	for i := range t.lists {
		t.lists[i] = list.New()
	}
	return t
}

func (t *TinyLFU[K, V]) hash(k K) uint64 { return maphash.Comparable(t.sk.seed, k) }

// Get returns a live value and records the access.
func (t *TinyLFU[K, V]) Get(key K) (V, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sk.add(t.hash(key))
	el, ok := t.items[key]
	var zero V
	if !ok {
		t.misses++
		return zero, false
	}
	e := el.Value.(*entry[K, V])
	if t.ttl > 0 && !t.clock.Now().Before(e.expires) {
		t.remove(el)
		t.misses++
		return zero, false
	}
	t.hits++
	switch e.seg {
	case window:
		t.lists[window].MoveToFront(el)
	case probation: // second hit: promote
		t.lists[probation].Remove(el)
		e.seg = protected
		t.items[key] = t.lists[protected].PushFront(e)
		if t.lists[protected].Len() > t.caps[protected] {
			old := t.lists[protected].Back()
			oe := old.Value.(*entry[K, V])
			t.lists[protected].Remove(old)
			oe.seg = probation
			t.items[oe.key] = t.lists[probation].PushFront(oe)
		}
	case protected:
		t.lists[protected].MoveToFront(el)
	}
	return e.val, true
}

// Set inserts or updates a value.
func (t *TinyLFU[K, V]) Set(key K, val V) {
	t.mu.Lock()
	defer t.mu.Unlock()
	exp := time.Time{}
	if t.ttl > 0 {
		exp = t.clock.Now().Add(t.ttl)
	}
	if el, ok := t.items[key]; ok {
		e := el.Value.(*entry[K, V])
		e.val, e.expires = val, exp
		return
	}
	t.items[key] = t.lists[window].PushFront(&entry[K, V]{key: key, val: val, seg: window, expires: exp})
	if t.lists[window].Len() <= t.caps[window] {
		return
	}
	cand := t.lists[window].Back()
	ce := cand.Value.(*entry[K, V])
	t.lists[window].Remove(cand)
	if t.lists[probation].Len()+t.lists[protected].Len() < t.caps[probation]+t.caps[protected] {
		ce.seg = probation
		t.items[ce.key] = t.lists[probation].PushFront(ce)
		return
	}
	victim := t.lists[probation].Back()
	if victim == nil {
		victim = t.lists[protected].Back()
	}
	ve := victim.Value.(*entry[K, V])
	if t.sk.freq(t.hash(ce.key)) > t.sk.freq(t.hash(ve.key)) {
		t.remove(victim)
		ce.seg = probation
		t.items[ce.key] = t.lists[probation].PushFront(ce)
		return
	}
	delete(t.items, ce.key) // admission denied
	t.rejected++
}

func (t *TinyLFU[K, V]) remove(el *list.Element) {
	e := el.Value.(*entry[K, V])
	t.lists[e.seg].Remove(el)
	delete(t.items, e.key)
}

// Stats reports hits, misses and admission rejections.
func (t *TinyLFU[K, V]) Stats() (hits, misses, rejected int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.hits, t.misses, t.rejected
}

// Len reports resident entries.
func (t *TinyLFU[K, V]) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.items)
}
