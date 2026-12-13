// Package roaringv2 re-exports the operations this repository uses from
// github.com/RoaringBitmap/roaring/v2 (run containers, SIMD-friendly
// kernels, serialisation).
//
// Verified against roaring v2.30.0 source: roaring.go:426 New() *Bitmap,
// :1953 BitmapOf(dat ...uint32) *Bitmap, :1794 And(x1, x2 *Bitmap) *Bitmap,
// :1747 Or, :1157 (*Bitmap).Add(x uint32), :1061 Contains, :1248
// GetCardinality() uint64, :1471 AndCardinality.
package roaringv2

import "github.com/RoaringBitmap/roaring/v2"

// IntersectCount returns |a AND b| without materialising the result.
func IntersectCount(a, b []uint32) uint64 {
	return roaring.BitmapOf(a...).AndCardinality(roaring.BitmapOf(b...))
}

// And returns the members of a AND b.
func And(a, b []uint32) []uint32 {
	return roaring.And(roaring.BitmapOf(a...), roaring.BitmapOf(b...)).ToArray()
}
