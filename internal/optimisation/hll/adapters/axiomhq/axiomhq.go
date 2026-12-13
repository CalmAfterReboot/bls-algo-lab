// Package axiomhq wraps github.com/axiomhq/hyperloglog (HyperLogLog with
// sparse representation and improved estimators).
//
// Verified against axiomhq/hyperloglog v0.3.0 source: hyperloglog.go:37
// New14() *Sketch, :186 (*Sketch).Insert(e []byte), :204 Estimate() uint64,
// :117 Merge(other *Sketch) error.
package axiomhq

import "github.com/axiomhq/hyperloglog"

// Sketch wraps an axiomhq sketch (not goroutine-safe).
type Sketch struct{ s *hyperloglog.Sketch }

// New14 returns a precision-14 sketch.
func New14() *Sketch { return &Sketch{s: hyperloglog.New14()} }

// Insert adds an item.
func (s *Sketch) Insert(b []byte) { s.s.Insert(b) }

// Estimate returns the distinct count.
func (s *Sketch) Estimate() uint64 { return s.s.Estimate() }

// Merge folds other in.
func (s *Sketch) Merge(o *Sketch) error { return s.s.Merge(o.s) }
