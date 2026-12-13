// Package hll estimates the number of distinct items in a stream with
// HyperLogLog (Flajolet et al., 2007) in fixed memory.
//
// Hash each item to 64 bits. The top p bits pick one of m = 2^p registers;
// each register keeps the maximum position of the first 1-bit seen in the
// remaining bits. Seeing a long run of leading zeros is rare, so the maximum
// encodes roughly log2 of the distinct count; a bias-corrected harmonic mean
// across registers gives the estimate, with standard error about
// 1.04/√m (0.81% at p = 14, using 16 KiB of one-byte registers). Small
// counts use linear counting on empty registers. Sketches with the same p
// and hash merge by register-wise maximum, so per-collector sketches combine
// into a global count. A map[string]struct{} gives an exact count until a
// botnet sprays millions of spoofed source IPs and the collector is
// OOM-killed. adapters/axiomhq wraps github.com/axiomhq/hyperloglog.
package hll

import (
	"hash/fnv"
	"math"
	"math/bits"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrPrecision rejects p outside [4, 18] or merges of different precisions.
const ErrPrecision = Error("hll: precision must be 4..18 and equal for merges")

// Sketch is a HyperLogLog sketch. Not goroutine-safe.
type Sketch struct {
	p    uint8
	regs []uint8
}

// New returns a sketch with 2^p registers.
func New(p uint8) (*Sketch, error) {
	if p < 4 || p > 18 {
		return nil, ErrPrecision
	}
	return &Sketch{p: p, regs: make([]uint8, 1<<p)}, nil
}

func hash64(b []byte) uint64 {
	h := fnv.New64a()
	h.Write(b)
	x := h.Sum64()
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ x>>31
}

// Insert adds an item.
func (s *Sketch) Insert(item []byte) {
	x := hash64(item)
	idx := x >> (64 - s.p)
	w := x<<s.p | 1<<(s.p-1) // guard bit bounds the run length
	rho := uint8(bits.LeadingZeros64(w)) + 1
	if rho > s.regs[idx] {
		s.regs[idx] = rho
	}
}

// Estimate returns the approximate distinct count.
func (s *Sketch) Estimate() uint64 {
	m := float64(len(s.regs))
	var sum float64
	zeros := 0
	for _, r := range s.regs {
		sum += math.Ldexp(1, -int(r))
		if r == 0 {
			zeros++
		}
	}
	var alpha float64
	switch len(s.regs) {
	case 16:
		alpha = 0.673
	case 32:
		alpha = 0.697
	case 64:
		alpha = 0.709
	default:
		alpha = 0.7213 / (1 + 1.079/m)
	}
	est := alpha * m * m / sum
	if est <= 2.5*m && zeros > 0 {
		est = m * math.Log(m/float64(zeros)) // linear counting
	}
	return uint64(est + 0.5)
}

// Merge folds other into s.
func (s *Sketch) Merge(other *Sketch) error {
	if other.p != s.p {
		return ErrPrecision
	}
	for i, r := range other.regs {
		s.regs[i] = max(s.regs[i], r)
	}
	return nil
}

// SizeBytes is the register memory.
func (s *Sketch) SizeBytes() int { return len(s.regs) }
