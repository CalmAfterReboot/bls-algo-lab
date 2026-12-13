// Package hdr is a log-linear "high dynamic range" histogram for latency
// percentiles, laid out like HdrHistogram.
//
// Values are grouped into power-of-two buckets, each split into a fixed number
// of linear sub-buckets chosen from the requested significant digits (3
// digits gives 2,048 sub-buckets). Every value is therefore recorded with
// bounded relative error, in fixed memory, in O(1). Quantiles walk the
// cumulative counts. Histograms with the same configuration merge by adding
// counts, which is the only correct way to get a fleet-wide p99: averaging
// per-server p99s is mathematically wrong. adapters/hdrhistogram wraps
// github.com/HdrHistogram/hdrhistogram-go.
package hdr

import (
	"math"
	"math/bits"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports invalid bounds or precision.
	ErrConfig = Error("hdr: need 1 <= sigfigs <= 5 and max >= 2")
	// ErrRange rejects values outside [0, max].
	ErrRange = Error("hdr: value out of range")
	// ErrMismatch rejects merging differently configured histograms.
	ErrMismatch = Error("hdr: incompatible histograms")
)

// Histogram records int64 values in [0, max]. Safe for concurrent use.
type Histogram struct {
	mu        sync.Mutex
	max       int64
	sigfigs   int
	halfMag   uint // log2(subBucketCount) - 1
	halfCount int64
	subMask   int64
	counts    []int64
	total     int64
}

// New returns a histogram tracking values up to max with sigfigs significant digits.
func New(max int64, sigfigs int) (*Histogram, error) {
	if sigfigs < 1 || sigfigs > 5 || max < 2 {
		return nil, ErrConfig
	}
	largest := 2 * int64(math.Pow10(sigfigs))
	subMag := uint(math.Ceil(math.Log2(float64(largest))))
	subCount := int64(1) << subMag
	h := &Histogram{max: max, sigfigs: sigfigs, halfMag: subMag - 1, halfCount: subCount / 2, subMask: subCount - 1}
	buckets := 1
	for smallest := subCount; smallest <= max; smallest <<= 1 {
		buckets++
		if smallest > math.MaxInt64/2 {
			break
		}
	}
	h.counts = make([]int64, int64(buckets+1)*h.halfCount)
	return h, nil
}

func (h *Histogram) index(v int64) int {
	bucket := int(64-bits.LeadingZeros64(uint64(v|h.subMask))) - int(h.halfMag+1)
	sub := v >> uint(bucket)
	return int((int64(bucket)+1)<<h.halfMag + sub - h.halfCount)
}

func (h *Histogram) highestEquivalent(i int) int64 {
	bucket := i>>h.halfMag - 1
	sub := int64(i)&(h.halfCount-1) + h.halfCount
	if bucket < 0 {
		sub -= h.halfCount
		bucket = 0
	}
	return sub<<uint(bucket) + (int64(1) << uint(bucket)) - 1
}

// Record adds one observation.
func (h *Histogram) Record(v int64) error {
	if v < 0 || v > h.max {
		return ErrRange
	}
	h.mu.Lock()
	h.counts[h.index(v)]++
	h.total++
	h.mu.Unlock()
	return nil
}

// Quantile returns the value at q in [0, 100] (e.g. 99.9).
func (h *Histogram) Quantile(q float64) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.total == 0 {
		return 0
	}
	want := max(1, int64(math.Ceil(q/100*float64(h.total))))
	var cum int64
	for i, c := range h.counts {
		if cum += c; cum >= want {
			return min(h.highestEquivalent(i), h.max)
		}
	}
	return h.max
}

// Count returns the number of observations.
func (h *Histogram) Count() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total
}

// Merge adds other's counts into h.
func (h *Histogram) Merge(other *Histogram) error {
	if h == other {
		return ErrMismatch
	}
	other.mu.Lock()
	defer other.mu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	if other.max != h.max || other.sigfigs != h.sigfigs {
		return ErrMismatch
	}
	for i, c := range other.counts {
		h.counts[i] += c
	}
	h.total += other.total
	return nil
}
