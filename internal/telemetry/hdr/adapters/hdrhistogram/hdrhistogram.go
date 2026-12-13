// Package hdrhistogram wraps github.com/HdrHistogram/hdrhistogram-go.
//
// Verified against hdrhistogram-go v1.4.0 source: hdr.go:99
// New(lowestDiscernibleValue, highestTrackableValue int64,
// numberOfSignificantValueDigits int) *Histogram, :370 RecordValue(v int64)
// error, :449 ValueAtQuantile(q float64) int64, :268 Merge(from *Histogram)
// (dropped int64). The library is not internally locked.
package hdrhistogram

import (
	"sync"

	hdrhist "github.com/HdrHistogram/hdrhistogram-go"
)

// Histogram is a locked hdrhistogram-go histogram.
type Histogram struct {
	mu sync.Mutex
	h  *hdrhist.Histogram
}

// New tracks values in [1, max] with sigfigs significant digits.
func New(max int64, sigfigs int) *Histogram { return &Histogram{h: hdrhist.New(1, max, sigfigs)} }

// Record adds a value.
func (h *Histogram) Record(v int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.h.RecordValue(v)
}

// Quantile returns the value at q (0-100).
func (h *Histogram) Quantile(q float64) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.h.ValueAtQuantile(q)
}

// Merge folds other into h and returns values dropped as out of range.
func (h *Histogram) Merge(other *Histogram) int64 {
	other.mu.Lock()
	defer other.mu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.h.Merge(other.h)
}
