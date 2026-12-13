// Package cuckoo implements a cuckoo filter (Fan et al., CoNEXT 2014):
// approximate set membership like a Bloom filter, but with deletion.
//
// Each item stores an 8-bit fingerprint in one of two 4-slot buckets:
// i1 = hash(x) and i2 = i1 XOR hash(fingerprint). Because i2 can be computed
// from i1 and the fingerprint alone, a full bucket can evict ("kick") a
// resident fingerprint to its alternate bucket, cuckoo-hashing style, without
// knowing the original item. Lookup checks two buckets; delete removes one
// matching fingerprint.
//
// Only delete items you know were inserted: deleting a never-inserted item
// can remove another item's identical fingerprint and create a false
// negative. A one-entry victim cache keeps the last kicked fingerprint when
// the table is full, so a failed insert never silently drops an existing item.
package cuckoo

import (
	"hash/fnv"
	"sync"
)

const (
	slots    = 4
	maxKicks = 500
)

// Rand chooses eviction victims.
type Rand interface{ IntN(n int) int }

// Set is the port: deletable approximate membership. The seiflotfy adapter
// has the same method set.
type Set interface {
	Insert(item []byte) bool
	Lookup(item []byte) bool
	Delete(item []byte) bool
}

type victim struct {
	used bool
	idx  uint64
	fp   byte
}

// Filter is a goroutine-safe cuckoo filter.
type Filter struct {
	mu      sync.Mutex
	buckets [][slots]byte
	mask    uint64
	count   int
	rnd     Rand
	victim  victim
}

// New sizes a filter for capacity items (rounded up to a power-of-two
// bucket count at roughly 95% target load).
func New(capacity int, r Rand) *Filter {
	n := uint64(1)
	for n*slots*95/100 < uint64(max(capacity, 1)) {
		n <<= 1
	}
	return &Filter{buckets: make([][slots]byte, n), mask: n - 1, rnd: r}
}

func (f *Filter) indexAndFP(item []byte) (uint64, byte) {
	h := fnv.New64a()
	h.Write(item)
	v := h.Sum64()
	fp := byte(v >> 56)
	if fp == 0 {
		fp = 1 // 0 marks an empty slot
	}
	return v & f.mask, fp
}

func (f *Filter) alt(i uint64, fp byte) uint64 {
	return (i ^ (uint64(fp) * 0x5bd1e995)) & f.mask
}

func (f *Filter) put(i uint64, fp byte) bool {
	for s := range slots {
		if f.buckets[i][s] == 0 {
			f.buckets[i][s] = fp
			return true
		}
	}
	return false
}

// Insert adds item; it returns false when the filter is full.
func (f *Filter) Insert(item []byte) bool {
	i1, fp := f.indexAndFP(item)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.victim.used {
		return false
	}
	i2 := f.alt(i1, fp)
	if f.put(i1, fp) || f.put(i2, fp) {
		f.count++
		return true
	}
	i := i1
	if f.rnd.IntN(2) == 1 {
		i = i2
	}
	for range maxKicks {
		s := f.rnd.IntN(slots)
		fp, f.buckets[i][s] = f.buckets[i][s], fp
		i = f.alt(i, fp)
		if f.put(i, fp) {
			f.count++
			return true
		}
	}
	f.victim = victim{used: true, idx: i, fp: fp}
	f.count++
	return true // stored in the victim cache; the next Insert reports full
}

// Lookup reports whether item may be present.
func (f *Filter) Lookup(item []byte) bool {
	i1, fp := f.indexAndFP(item)
	f.mu.Lock()
	defer f.mu.Unlock()
	i2 := f.alt(i1, fp)
	if f.victim.used && f.victim.fp == fp && (f.victim.idx == i1 || f.victim.idx == i2) {
		return true
	}
	for s := range slots {
		if f.buckets[i1][s] == fp || f.buckets[i2][s] == fp {
			return true
		}
	}
	return false
}

// Delete removes one copy of item's fingerprint.
func (f *Filter) Delete(item []byte) bool {
	i1, fp := f.indexAndFP(item)
	f.mu.Lock()
	defer f.mu.Unlock()
	i2 := f.alt(i1, fp)
	for _, i := range []uint64{i1, i2} {
		for s := range slots {
			if f.buckets[i][s] == fp {
				f.buckets[i][s] = 0
				f.count--
				if v := f.victim; v.used && (f.put(v.idx, v.fp) || f.put(f.alt(v.idx, v.fp), v.fp)) {
					f.victim.used = false // room again: move the victim back in
				}
				return true
			}
		}
	}
	if f.victim.used && f.victim.fp == fp && (f.victim.idx == i1 || f.victim.idx == i2) {
		f.victim.used = false
		f.count--
		return true
	}
	return false
}

// Count reports stored fingerprints.
func (f *Filter) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.count
}
