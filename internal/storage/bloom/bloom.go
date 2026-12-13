// Package bloom implements a Bloom filter: a bit array probed at k positions
// per item. "Not present" answers are always right (no false negatives);
// "present" answers are wrong with a tunable probability p.
//
// For n items and target p: m = -n·ln p / (ln 2)² bits and k = (m/n)·ln 2
// probes, about 9.6 bits per item at 1% and 14.4 at 0.1% (1M IOCs at 0.1%
// is about 1.8 MB). Positions come from double hashing (Kirsch-Mitzenmacher):
// index_i = h1 + i·h2 mod m. Overfilling past n drives p towards 1, so the
// filter tracks its count and reports OverCapacity. Standard Bloom filters
// cannot delete; see storage/cuckoo for that.
//
// Checker shows the production pattern: the filter only screens, and every
// "maybe" is confirmed against the authoritative store.
package bloom

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"math/bits"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports invalid sizing.
const ErrConfig = Error("bloom: need n >= 1 and 0 < p < 1")

// Set is the port: the in-repo Filter and the bits-and-blooms adapter fit it.
type Set interface {
	Add(item []byte)
	Test(item []byte) bool
}

// Filter is a goroutine-safe Bloom filter.
type Filter struct {
	mu    sync.RWMutex
	words []uint64
	m     uint64
	k     uint64
	n     uint64 // design capacity
	count uint64
}

// NewWithEstimates sizes a filter for n items at false-positive rate p.
func NewWithEstimates(n uint64, p float64) (*Filter, error) {
	if n < 1 || p <= 0 || p >= 1 {
		return nil, ErrConfig
	}
	m := uint64(math.Ceil(-float64(n) * math.Log(p) / (math.Ln2 * math.Ln2)))
	k := uint64(math.Max(1, math.Round(float64(m)/float64(n)*math.Ln2)))
	return &Filter{words: make([]uint64, (m+63)/64), m: m, k: k, n: n}, nil
}

func (f *Filter) hashes(item []byte) (uint64, uint64) {
	h := fnv.New64a()
	h.Write(item)
	h1 := h.Sum64()
	h2 := h1 * 0x9e3779b97f4a7c15 // splitmix-style remix
	h2 ^= h2 >> 31
	return h1, h2 | 1 // odd step visits distinct positions
}

// Add inserts item.
func (f *Filter) Add(item []byte) {
	h1, h2 := f.hashes(item)
	f.mu.Lock()
	for i := range f.k {
		pos := (h1 + i*h2) % f.m
		f.words[pos/64] |= 1 << (pos % 64)
	}
	f.count++
	f.mu.Unlock()
}

// Test reports whether item may be present.
func (f *Filter) Test(item []byte) bool {
	h1, h2 := f.hashes(item)
	f.mu.RLock()
	defer f.mu.RUnlock()
	for i := range f.k {
		pos := (h1 + i*h2) % f.m
		if f.words[pos/64]&(1<<(pos%64)) == 0 {
			return false
		}
	}
	return true
}

// Stats describes the filter.
type Stats struct {
	Bits, Hashes, Count, Capacity uint64
	FillRatio, EstimatedFP        float64
}

// Stats reports size, fill and the current estimated false-positive rate
// (fill ratio ^ k).
func (f *Filter) Stats() Stats {
	f.mu.RLock()
	defer f.mu.RUnlock()
	ones := 0
	for _, w := range f.words {
		ones += bits.OnesCount64(w)
	}
	fill := float64(ones) / float64(f.m)
	return Stats{Bits: f.m, Hashes: f.k, Count: f.count, Capacity: f.n, FillRatio: fill, EstimatedFP: math.Pow(fill, float64(f.k))}
}

// OverCapacity reports whether more items were added than the filter was sized for.
func (f *Filter) OverCapacity() bool { return f.Stats().Count > f.n }

// Confirmer is the authoritative lookup (database, threat-intel API).
type Confirmer interface {
	Contains(ctx context.Context, item string) (bool, error)
}

// Checker screens with a Set and confirms positives.
type Checker struct {
	set     Set
	confirm Confirmer
}

// NewChecker wires the prefilter and the authoritative source.
func NewChecker(s Set, c Confirmer) *Checker { return &Checker{set: s, confirm: c} }

// IsMalicious answers definitively; most clean lookups never reach Confirmer.
func (c *Checker) IsMalicious(ctx context.Context, ioc string) (bool, error) {
	if !c.set.Test([]byte(ioc)) {
		return false, nil
	}
	ok, err := c.confirm.Contains(ctx, ioc)
	if err != nil {
		return false, fmt.Errorf("bloom: confirm: %w", err)
	}
	return ok, nil
}
