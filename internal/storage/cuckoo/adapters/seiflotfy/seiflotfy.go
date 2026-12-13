// Package seiflotfy adapts github.com/seiflotfy/cuckoofilter to cuckoo.Set.
//
// Verified against commit a2f2c23f1771 (2024-07-15; the repository has no
// tags): package name is "cuckoo"; cuckoofilter.go:21
// NewFilter(capacity uint) *Filter with Insert/Lookup/Delete(data []byte) bool.
// *cuckoo.Filter already satisfies cuckoo.Set; this file only provides a
// constructor typed as the port. The library is not internally locked.
package seiflotfy

import (
	"sync"

	cuckoofilter "github.com/seiflotfy/cuckoofilter"
)

// Set serialises access to a seiflotfy filter.
type Set struct {
	mu sync.Mutex
	f  *cuckoofilter.Filter
}

// New sizes a filter for capacity items.
func New(capacity uint) *Set { return &Set{f: cuckoofilter.NewFilter(capacity)} }

// Insert implements cuckoo.Set.
func (s *Set) Insert(b []byte) bool { s.mu.Lock(); defer s.mu.Unlock(); return s.f.Insert(b) }

// Lookup implements cuckoo.Set.
func (s *Set) Lookup(b []byte) bool { s.mu.Lock(); defer s.mu.Unlock(); return s.f.Lookup(b) }

// Delete implements cuckoo.Set.
func (s *Set) Delete(b []byte) bool { s.mu.Lock(); defer s.mu.Unlock(); return s.f.Delete(b) }
