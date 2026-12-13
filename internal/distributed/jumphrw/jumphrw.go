// Package jumphrw implements two coordination-free placement functions.
//
// Jump consistent hash (Lamping & Veach, 2014) maps a 64-bit key to one of n
// numbered buckets in O(ln n) time with no memory and near-perfect balance.
// When n grows to n+1, only 1/(n+1) of keys move, all to the new bucket. It
// only supports adding or removing the highest-numbered bucket, so it suits
// shards, not arbitrary node churn.
//
// Rendezvous (highest random weight) hashing (Thaler & Ravishankar) scores
// every node with hash(node, key) and picks the highest. Removing any node
// only moves the keys it owned. Cost is O(nodes) per lookup; weights are
// supported with score = -w / ln(u).
package jumphrw

import (
	"hash/fnv"
	"math"
)

// Jump returns the bucket in [0, buckets) for key.
func Jump(key uint64, buckets int) int {
	if buckets <= 0 {
		return -1
	}
	b, j := int64(-1), int64(0)
	for j < int64(buckets) {
		b = j
		key = key*2862933555777941757 + 1
		j = int64(float64(b+1) * (float64(int64(1)<<31) / float64((key>>33)+1)))
	}
	return int(b)
}

func score(node, key string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(node))
	h.Write([]byte{0})
	h.Write([]byte(key))
	x := h.Sum64()
	x ^= x >> 33
	x *= 0xc4ceb9fe1a85ec53
	x ^= x >> 33
	return x
}

// Node is a rendezvous candidate with a relative weight (> 0).
type Node struct {
	Name   string
	Weight float64
}

// Rendezvous returns the highest-scoring node for key (weighted HRW).
func Rendezvous(nodes []Node, key string) (string, bool) {
	best, bestScore := "", math.Inf(-1)
	for _, n := range nodes {
		if n.Weight <= 0 {
			continue
		}
		u := (float64(score(n.Name, key)>>11) + 0.5) / (1 << 53) // uniform in (0,1)
		s := -n.Weight / math.Log(u)
		if s > bestScore {
			best, bestScore = n.Name, s
		}
	}
	return best, best != ""
}

// KeyHash turns a string key into Jump's 64-bit input (FNV-1a plus a
// finaliser so similar keys spread across the whole 64-bit space).
func KeyHash(key string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(key))
	x := h.Sum64()
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ (x >> 31)
}
