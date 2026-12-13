// Package gorilla compresses (timestamp, float64) series with the scheme
// from Facebook's Gorilla TSDB (Pelkonen et al., VLDB 2015), also used by
// Prometheus' XOR chunks.
//
// Timestamps: store the first, then delta-of-delta. Regular scrapes give
// dod = 0, encoded as a single '0' bit; small jitter fits 7, 9 or 12 bits
// behind a short prefix. Values: XOR each float64 with the previous one.
// Unchanged values cost one bit; slowly changing values share sign, exponent
// and leading mantissa bits, so only the "meaningful" middle bits are stored,
// reusing the previous window when it still fits. Regular metrics shrink to
// roughly 1-2 bytes per sample. The paper's largest dod bucket is 32 bits;
// this version stores 64 so any int64 timestamp round-trips. Compression
// cannot rescue high label cardinality: a million tiny series still cost a
// million chunk headers and index entries.
package gorilla

import (
	"math"
	"math/bits"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrCorrupt reports a truncated or invalid stream.
const ErrCorrupt = Error("gorilla: corrupt stream")

type bitWriter struct {
	buf  []byte
	nbit uint8 // bits used in last byte
}

func (w *bitWriter) writeBit(b bool) {
	if w.nbit == 0 {
		w.buf = append(w.buf, 0)
		w.nbit = 8
	}
	w.nbit--
	if b {
		w.buf[len(w.buf)-1] |= 1 << w.nbit
	}
}

func (w *bitWriter) writeBits(v uint64, n int) {
	for i := n - 1; i >= 0; i-- {
		w.writeBit(v>>uint(i)&1 == 1)
	}
}

type bitReader struct {
	buf []byte
	pos int // bit position
}

func (r *bitReader) readBit() (bool, error) {
	if r.pos >= len(r.buf)*8 {
		return false, ErrCorrupt
	}
	b := r.buf[r.pos/8]>>(7-uint(r.pos%8))&1 == 1
	r.pos++
	return b, nil
}

func (r *bitReader) readBits(n int) (uint64, error) {
	var v uint64
	for range n {
		b, err := r.readBit()
		if err != nil {
			return 0, err
		}
		v <<= 1
		if b {
			v |= 1
		}
	}
	return v, nil
}

// Encoder appends samples.
type Encoder struct {
	w           bitWriter
	n           int
	t, delta    int64
	v           uint64
	lead, trail int
}

// NewEncoder returns an empty encoder.
func NewEncoder() *Encoder { return &Encoder{lead: -1} }

// Append adds a sample (timestamps should be non-decreasing).
func (e *Encoder) Append(t int64, v float64) {
	vb := math.Float64bits(v)
	switch e.n {
	case 0:
		e.w.writeBits(uint64(t), 64)
		e.w.writeBits(vb, 64)
	default:
		d := t - e.t
		dod := d - e.delta
		switch {
		case dod == 0:
			e.w.writeBit(false)
		case dod >= -63 && dod <= 64:
			e.w.writeBits(0b10, 2)
			e.w.writeBits(uint64(dod+63), 7)
		case dod >= -255 && dod <= 256:
			e.w.writeBits(0b110, 3)
			e.w.writeBits(uint64(dod+255), 9)
		case dod >= -2047 && dod <= 2048:
			e.w.writeBits(0b1110, 4)
			e.w.writeBits(uint64(dod+2047), 12)
		default:
			e.w.writeBits(0b1111, 4)
			e.w.writeBits(uint64(dod), 64)
		}
		e.delta = d
		e.writeValue(vb)
	}
	e.t, e.v = t, vb
	e.n++
}

func (e *Encoder) writeValue(vb uint64) {
	x := vb ^ e.v
	if x == 0 {
		e.w.writeBit(false)
		return
	}
	e.w.writeBit(true)
	lead, trail := min(bits.LeadingZeros64(x), 31), bits.TrailingZeros64(x)
	if e.lead >= 0 && lead >= e.lead && trail >= e.trail {
		e.w.writeBit(false) // reuse previous window
		e.w.writeBits(x>>uint(e.trail), 64-e.lead-e.trail)
		return
	}
	e.w.writeBit(true)
	sig := 64 - lead - trail
	e.w.writeBits(uint64(lead), 5)
	e.w.writeBits(uint64(sig-1), 6)
	e.w.writeBits(x>>uint(trail), sig)
	e.lead, e.trail = lead, trail
}

// Bytes returns the encoded chunk and the sample count to store with it.
func (e *Encoder) Bytes() ([]byte, int) { return e.w.buf, e.n }

// Decode returns n samples from a chunk.
func Decode(chunk []byte, n int) ([]int64, []float64, error) {
	r := &bitReader{buf: chunk}
	ts := make([]int64, 0, n)
	vs := make([]float64, 0, n)
	var t, delta int64
	var v uint64
	lead, trail := 0, 0
	for i := range n {
		if i == 0 {
			a, err := r.readBits(64)
			if err != nil {
				return nil, nil, err
			}
			b, err := r.readBits(64)
			if err != nil {
				return nil, nil, err
			}
			t, v = int64(a), b
			ts, vs = append(ts, t), append(vs, math.Float64frombits(v))
			continue
		}
		dod, err := readDoD(r)
		if err != nil {
			return nil, nil, err
		}
		delta += dod
		t += delta
		bit, err := r.readBit()
		if err != nil {
			return nil, nil, err
		}
		if bit {
			fresh, err := r.readBit()
			if err != nil {
				return nil, nil, err
			}
			if fresh {
				l, err1 := r.readBits(5)
				s, err2 := r.readBits(6)
				if err1 != nil || err2 != nil {
					return nil, nil, ErrCorrupt
				}
				lead = int(l)
				trail = 64 - lead - int(s+1)
				if trail < 0 {
					return nil, nil, ErrCorrupt
				}
			}
			m, err := r.readBits(64 - lead - trail)
			if err != nil {
				return nil, nil, err
			}
			v ^= m << uint(trail)
		}
		ts, vs = append(ts, t), append(vs, math.Float64frombits(v))
	}
	return ts, vs, nil
}

func readDoD(r *bitReader) (int64, error) {
	prefix := 0
	for prefix < 4 {
		b, err := r.readBit()
		if err != nil {
			return 0, err
		}
		if !b {
			break
		}
		prefix++
	}
	widths := [...]struct {
		bits int
		bias int64
	}{{0, 0}, {7, 63}, {9, 255}, {12, 2047}, {64, 0}}
	w := widths[prefix]
	if w.bits == 0 {
		return 0, nil
	}
	x, err := r.readBits(w.bits)
	if err != nil {
		return 0, err
	}
	return int64(x) - w.bias, nil
}
