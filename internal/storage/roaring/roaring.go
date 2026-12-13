// Package roaring is a compact Roaring bitmap (Chambi, Lemire et al.) for
// fast set algebra over 32-bit IDs: "severity=high AND site=north AND vlan=20".
//
// The 32-bit space is split by the high 16 bits into chunks of 65,536 values.
// Each chunk is stored as whichever container is smaller: a sorted array of
// uint16 (up to 4,096 values, 8 KiB at most) or a 65,536-bit bitmap (always
// 8 KiB). AND/OR then work chunk by chunk: array-array by merging,
// bitmap-bitmap by word-wise AND/OR, mixed by probing. Real Roaring adds run
// containers and SIMD; adapters/roaringv2 wraps
// github.com/RoaringBitmap/roaring/v2. Map sparse random 64-bit hashes to
// dense sequential IDs first, or compression disappears.
package roaring

import (
	"math/bits"
	"slices"
	"sort"
)

const arrayMax = 4096

type container struct {
	arr []uint16 // sorted, when bm == nil
	bm  *[1024]uint64
	n   int
}

func (c *container) add(lo uint16) {
	if c.bm != nil {
		w, b := lo>>6, uint64(1)<<(lo&63)
		if c.bm[w]&b == 0 {
			c.bm[w] |= b
			c.n++
		}
		return
	}
	i, found := slices.BinarySearch(c.arr, lo)
	if found {
		return
	}
	c.arr = slices.Insert(c.arr, i, lo)
	c.n++
	if c.n > arrayMax {
		c.toBitmap()
	}
}

func (c *container) toBitmap() {
	bm := new([1024]uint64)
	for _, v := range c.arr {
		bm[v>>6] |= 1 << (v & 63)
	}
	c.bm, c.arr = bm, nil
}

func (c *container) contains(lo uint16) bool {
	if c.bm != nil {
		return c.bm[lo>>6]&(1<<(lo&63)) != 0
	}
	_, ok := slices.BinarySearch(c.arr, lo)
	return ok
}

func fromBitmap(bm *[1024]uint64) container {
	n := 0
	for _, w := range bm {
		n += bits.OnesCount64(w)
	}
	if n > arrayMax {
		return container{bm: bm, n: n}
	}
	arr := make([]uint16, 0, n)
	for i, w := range bm {
		for w != 0 {
			arr = append(arr, uint16(i*64+bits.TrailingZeros64(w)))
			w &= w - 1
		}
	}
	return container{arr: arr, n: n}
}

func (c *container) bitmap() *[1024]uint64 {
	if c.bm != nil {
		return c.bm
	}
	bm := new([1024]uint64)
	for _, v := range c.arr {
		bm[v>>6] |= 1 << (v & 63)
	}
	return bm
}

func and(a, b *container) container {
	if a.bm == nil && b.bm == nil {
		var out []uint16
		for i, j := 0, 0; i < len(a.arr) && j < len(b.arr); {
			switch {
			case a.arr[i] == b.arr[j]:
				out = append(out, a.arr[i])
				i++
				j++
			case a.arr[i] < b.arr[j]:
				i++
			default:
				j++
			}
		}
		return container{arr: out, n: len(out)}
	}
	if a.bm == nil || b.bm == nil {
		arr, bm := a, b
		if a.bm != nil {
			arr, bm = b, a
		}
		var out []uint16
		for _, v := range arr.arr {
			if bm.contains(v) {
				out = append(out, v)
			}
		}
		return container{arr: out, n: len(out)}
	}
	r := new([1024]uint64)
	for i := range r {
		r[i] = a.bm[i] & b.bm[i]
	}
	return fromBitmap(r)
}

func or(a, b *container) container {
	ab, bb := a.bitmap(), b.bitmap()
	r := new([1024]uint64)
	for i := range r {
		r[i] = ab[i] | bb[i]
	}
	return fromBitmap(r)
}

// Bitmap is a set of uint32. Not goroutine-safe.
type Bitmap struct {
	keys  []uint16
	conts []container
}

// New returns an empty bitmap.
func New() *Bitmap { return &Bitmap{} }

// Of builds a bitmap from values.
func Of(vs ...uint32) *Bitmap {
	b := New()
	for _, v := range vs {
		b.Add(v)
	}
	return b
}

func (b *Bitmap) find(hi uint16) (int, bool) {
	i := sort.Search(len(b.keys), func(i int) bool { return b.keys[i] >= hi })
	return i, i < len(b.keys) && b.keys[i] == hi
}

// Add inserts x.
func (b *Bitmap) Add(x uint32) {
	hi, lo := uint16(x>>16), uint16(x)
	i, ok := b.find(hi)
	if !ok {
		b.keys = slices.Insert(b.keys, i, hi)
		b.conts = slices.Insert(b.conts, i, container{})
	}
	b.conts[i].add(lo)
}

// Contains reports membership.
func (b *Bitmap) Contains(x uint32) bool {
	i, ok := b.find(uint16(x >> 16))
	return ok && b.conts[i].contains(uint16(x))
}

// Cardinality counts members.
func (b *Bitmap) Cardinality() int {
	n := 0
	for i := range b.conts {
		n += b.conts[i].n
	}
	return n
}

// And returns the intersection.
func And(x, y *Bitmap) *Bitmap {
	out := New()
	for i, j := 0, 0; i < len(x.keys) && j < len(y.keys); {
		switch {
		case x.keys[i] == y.keys[j]:
			if c := and(&x.conts[i], &y.conts[j]); c.n > 0 {
				out.keys = append(out.keys, x.keys[i])
				out.conts = append(out.conts, c)
			}
			i++
			j++
		case x.keys[i] < y.keys[j]:
			i++
		default:
			j++
		}
	}
	return out
}

// Or returns the union.
func Or(x, y *Bitmap) *Bitmap {
	out := New()
	i, j := 0, 0
	for i < len(x.keys) || j < len(y.keys) {
		switch {
		case j == len(y.keys) || (i < len(x.keys) && x.keys[i] < y.keys[j]):
			out.keys, out.conts = append(out.keys, x.keys[i]), append(out.conts, clone(x.conts[i]))
			i++
		case i == len(x.keys) || y.keys[j] < x.keys[i]:
			out.keys, out.conts = append(out.keys, y.keys[j]), append(out.conts, clone(y.conts[j]))
			j++
		default:
			out.keys, out.conts = append(out.keys, x.keys[i]), append(out.conts, or(&x.conts[i], &y.conts[j]))
			i++
			j++
		}
	}
	return out
}

func clone(c container) container {
	if c.bm != nil {
		bm := *c.bm
		return container{bm: &bm, n: c.n}
	}
	return container{arr: slices.Clone(c.arr), n: c.n}
}

// SizeBytes approximates payload memory (containers only).
func (b *Bitmap) SizeBytes() int {
	n := 0
	for _, c := range b.conts {
		if c.bm != nil {
			n += 8192
		} else {
			n += 2 * len(c.arr)
		}
	}
	return n
}
