// Package bitsandblooms adapts github.com/bits-and-blooms/bloom/v3 to bloom.Set.
//
// Verified against bloom v3.7.2 source: bloom.go:141
// NewWithEstimates(n uint, fp float64) *BloomFilter, :162 Add(data []byte)
// *BloomFilter (returns the filter, so a wrapper is needed to match
// bloom.Set) and :200 Test(data []byte) bool. The library is not internally
// locked, so the wrapper serialises access.
package bitsandblooms

import (
	"sync"

	"github.com/bits-and-blooms/bloom/v3"
)

// Set wraps a BloomFilter.
type Set struct {
	mu sync.RWMutex
	f  *bloom.BloomFilter
}

// New sizes a filter for n items at false-positive rate fp.
func New(n uint, fp float64) *Set { return &Set{f: bloom.NewWithEstimates(n, fp)} }

// Add implements bloom.Set.
func (s *Set) Add(item []byte) {
	s.mu.Lock()
	s.f.Add(item)
	s.mu.Unlock()
}

// Test implements bloom.Set.
func (s *Set) Test(item []byte) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.f.Test(item)
}
