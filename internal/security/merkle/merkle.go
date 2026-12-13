// Package merkle implements the RFC 9162 (Certificate Transparency v2) Merkle
// tree: tamper-evident logs with O(log n) inclusion proofs.
//
// Leaves hash as SHA-256(0x00 || data) and interior nodes as
// SHA-256(0x01 || left || right). The distinct prefixes are what stop a
// second-preimage attack in which an interior node is presented as a leaf;
// the draft's library did not domain-separate, so this is in-repo.
// MTH(D[n]) splits at k, the largest power of two smaller than n, which lets
// the tree grow append-only without rebalancing.
package merkle

import (
	"crypto/sha256"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrIndex reports an index outside the tree.
const ErrIndex = Error("merkle: index out of range")

// Hash is a SHA-256 digest.
type Hash = [32]byte

// LeafHash returns SHA-256(0x00 || data).
func LeafHash(data []byte) Hash {
	return sha256.Sum256(append([]byte{0x00}, data...))
}

func nodeHash(l, r Hash) Hash {
	b := make([]byte, 0, 65)
	b = append(append(append(b, 0x01), l[:]...), r[:]...)
	return sha256.Sum256(b)
}

// Log is an append-only Merkle log. Safe for concurrent use.
type Log struct {
	mu     sync.RWMutex
	leaves []Hash
}

// NewLog returns an empty log.
func NewLog() *Log { return &Log{} }

// Append adds an entry and returns its index.
func (l *Log) Append(data []byte) uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.leaves = append(l.leaves, LeafHash(data))
	return uint64(len(l.leaves) - 1)
}

// Size reports the number of leaves.
func (l *Log) Size() uint64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return uint64(len(l.leaves))
}

// Root returns MTH of the current log (SHA-256 of "" for an empty log).
func (l *Log) Root() Hash {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if len(l.leaves) == 0 {
		return sha256.Sum256(nil)
	}
	return mth(l.leaves)
}

// InclusionProof returns PATH(index, D[size]) for the current log.
func (l *Log) InclusionProof(index uint64) ([]Hash, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if index >= uint64(len(l.leaves)) {
		return nil, ErrIndex
	}
	return path(index, l.leaves), nil
}

func split(n int) int {
	k := 1
	for k<<1 < n {
		k <<= 1
	}
	return k
}

func mth(d []Hash) Hash {
	if len(d) == 1 {
		return d[0]
	}
	k := split(len(d))
	return nodeHash(mth(d[:k]), mth(d[k:]))
}

func path(m uint64, d []Hash) []Hash {
	if len(d) <= 1 {
		return nil
	}
	k := uint64(split(len(d)))
	if m < k {
		return append(path(m, d[:k]), mth(d[k:]))
	}
	return append(path(m-k, d[k:]), mth(d[:k]))
}

// VerifyInclusion checks a proof with the algorithm in RFC 9162 §2.1.3.2.
func VerifyInclusion(index, size uint64, leaf Hash, proof []Hash, root Hash) bool {
	if index >= size {
		return false
	}
	fn, sn, r := index, size-1, leaf
	for _, p := range proof {
		if sn == 0 {
			return false
		}
		if fn&1 == 1 || fn == sn {
			r = nodeHash(p, r)
			if fn&1 == 0 {
				for fn&1 == 0 && fn != 0 {
					fn >>= 1
					sn >>= 1
				}
			}
		} else {
			r = nodeHash(r, p)
		}
		fn >>= 1
		sn >>= 1
	}
	return sn == 0 && r == root
}
