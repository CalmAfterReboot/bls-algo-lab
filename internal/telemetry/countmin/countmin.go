// Package countmin implements a Count-Min sketch (Cormode & Muthukrishnan,
// 2005) and a heavy-hitter tracker on top of it.
//
// A d×w matrix of counters with one hash per row: Add increments one counter
// per row, Estimate takes the minimum across rows. Collisions only add, so
// estimates never undercount, and with w = ⌈e/ε⌉ and d = ⌈ln(1/δ)⌉ an
// estimate exceeds the true count by more than ε·N with probability at most
// δ, in fixed memory regardless of how many distinct keys appear. Use it for
// DDoS top-talkers or hot cache keys. It estimates frequency, not the number
// of distinct keys (that is HyperLogLog), and counters must be decayed or
// reset, or yesterday's heavy hitters never leave.
package countmin

import (
	"container/heap"
	"hash/fnv"
	"math"
	"sort"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports out-of-range parameters.
const ErrConfig = Error("countmin: need 0 < epsilon, delta < 1")

// Sketch is a goroutine-safe Count-Min sketch.
type Sketch struct {
	mu    sync.Mutex
	w, d  uint64
	table [][]uint64
	total uint64
}

// NewWithEstimates sizes the sketch for error epsilon (fraction of the total
// count) with confidence 1-delta.
func NewWithEstimates(epsilon, delta float64) (*Sketch, error) {
	if epsilon <= 0 || epsilon >= 1 || delta <= 0 || delta >= 1 {
		return nil, ErrConfig
	}
	w := uint64(math.Ceil(math.E / epsilon))
	d := uint64(math.Ceil(math.Log(1 / delta)))
	t := make([][]uint64, d)
	for i := range t {
		t[i] = make([]uint64, w)
	}
	return &Sketch{w: w, d: d, table: t}, nil
}

func (s *Sketch) hashes(key []byte) (uint64, uint64) {
	h := fnv.New64a()
	h.Write(key)
	a := h.Sum64()
	b := a*0x9e3779b97f4a7c15 ^ a>>29
	return a, b | 1
}

// Add counts n occurrences of key (conservative update: only the minimum
// counters are raised, which tightens estimates).
func (s *Sketch) Add(key []byte, n uint64) uint64 {
	a, b := s.hashes(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total += n
	est := uint64(math.MaxUint64)
	for i := range s.d {
		est = min(est, s.table[i][(a+i*b)%s.w])
	}
	target := est + n
	for i := range s.d {
		c := &s.table[i][(a+i*b)%s.w]
		*c = max(*c, target)
	}
	return target
}

// Estimate returns an upper bound on key's count.
func (s *Sketch) Estimate(key []byte) uint64 {
	a, b := s.hashes(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	est := uint64(math.MaxUint64)
	for i := range s.d {
		est = min(est, s.table[i][(a+i*b)%s.w])
	}
	return est
}

// Decay halves every counter (call it on a schedule to age out old traffic).
func (s *Sketch) Decay() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range s.table {
		for j := range row {
			row[j] >>= 1
		}
	}
	s.total >>= 1
}

// Dims reports width and depth.
func (s *Sketch) Dims() (w, d uint64) { return s.w, s.d }

type item struct {
	key   string
	count uint64
}

type minHeap []item

func (h minHeap) Len() int           { return len(h) }
func (h minHeap) Less(i, j int) bool { return h[i].count < h[j].count }
func (h minHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)        { *h = append(*h, x.(item)) }
func (h *minHeap) Pop() any {
	o := *h
	it := o[len(o)-1]
	*h = o[:len(o)-1]
	return it
}

// TopK tracks the k heaviest keys seen through a Sketch.
type TopK struct {
	mu     sync.Mutex
	sketch *Sketch
	k      int
	h      minHeap
	pos    map[string]bool
}

// NewTopK wraps a sketch.
func NewTopK(s *Sketch, k int) *TopK { return &TopK{sketch: s, k: k, pos: map[string]bool{}} }

// Add counts key and updates the leaderboard.
func (t *TopK) Add(key string, n uint64) {
	est := t.sketch.Add([]byte(key), n)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pos[key] {
		for i := range t.h {
			if t.h[i].key == key {
				t.h[i].count = est
				heap.Fix(&t.h, i)
				return
			}
		}
	}
	if len(t.h) < t.k {
		heap.Push(&t.h, item{key, est})
		t.pos[key] = true
	} else if est > t.h[0].count {
		delete(t.pos, t.h[0].key)
		t.h[0] = item{key, est}
		t.pos[key] = true
		heap.Fix(&t.h, 0)
	}
}

// Top returns keys by descending estimate.
func (t *TopK) Top() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	cp := append(minHeap(nil), t.h...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].count > cp[j].count })
	out := make([]string, len(cp))
	for i, it := range cp {
		out[i] = it.key
	}
	return out
}
