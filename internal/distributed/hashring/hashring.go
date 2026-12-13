// Package hashring implements consistent hashing with virtual nodes.
//
// Members and keys are hashed onto the same 64-bit ring; a key belongs to the
// first member point clockwise from it. Adding or removing one of N members
// therefore moves only about 1/N of the keys, whereas hash(key) % N remaps
// almost all of them and turns a single cache-node restart into a stampede on
// the database. Each member is placed at many points (virtual nodes) so load
// evens out. adapters/buraksezer wraps github.com/buraksezer/consistent,
// which adds bounded loads on top.
package hashring

import (
	"hash/fnv"
	"sort"
	"strconv"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrEmpty is returned by Locate on an empty ring.
const ErrEmpty = Error("hashring: no members")

// Hasher has the same shape as buraksezer/consistent's Hasher.
type Hasher interface{ Sum64([]byte) uint64 }

// FNV is the default Hasher (FNV-1a 64 with a final avalanche mix).
type FNV struct{}

// Sum64 implements Hasher.
func (FNV) Sum64(b []byte) uint64 {
	h := fnv.New64a()
	h.Write(b)
	x := h.Sum64()
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	return x
}

// Ring is a goroutine-safe consistent-hash ring.
type Ring struct {
	mu     sync.RWMutex
	vnodes int
	h      Hasher
	points []uint64
	owner  map[uint64]string
}

// New returns an empty ring with vnodes points per member.
func New(vnodes int, h Hasher) *Ring {
	if vnodes < 1 {
		vnodes = 160
	}
	if h == nil {
		h = FNV{}
	}
	return &Ring{vnodes: vnodes, h: h, owner: map[uint64]string{}}
}

// Add places member on the ring.
func (r *Ring) Add(member string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.vnodes {
		p := r.h.Sum64([]byte(member + "#" + strconv.Itoa(i)))
		if _, taken := r.owner[p]; !taken {
			r.owner[p] = member
			r.points = append(r.points, p)
		}
	}
	sort.Slice(r.points, func(i, j int) bool { return r.points[i] < r.points[j] })
}

// Remove deletes member's points.
func (r *Ring) Remove(member string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.points[:0]
	for _, p := range r.points {
		if r.owner[p] == member {
			delete(r.owner, p)
			continue
		}
		kept = append(kept, p)
	}
	r.points = kept
}

// Locate returns the member owning key.
func (r *Ring) Locate(key string) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.points) == 0 {
		return "", ErrEmpty
	}
	h := r.h.Sum64([]byte(key))
	i := sort.Search(len(r.points), func(i int) bool { return r.points[i] >= h })
	if i == len(r.points) {
		i = 0 // wrap around the ring
	}
	return r.owner[r.points[i]], nil
}
