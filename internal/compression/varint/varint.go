// Package varint encodes integers in as few bytes as their magnitude needs,
// the Protocol Buffers wire format, via encoding/binary.
//
// Each byte carries 7 payload bits and a continuation bit, so values below
// 128 take one byte and a uint64 takes at most 10. Signed values go through
// ZigZag first (0→0, -1→1, 1→2, -2→3, …) so small negatives stay small:
// writing -1 with PutUvarint(uint64(-1)) costs 10 bytes; PutVarint costs 1.
// Sorted ID lists (search postings, SIEM indexes) become tiny when stored as
// deltas. Decoding untrusted input must check the byte count binary.Uvarint
// returns (0 = truncated, < 0 = overflow) and cap list lengths before
// allocating.
package varint

import "encoding/binary"

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrCorrupt reports truncation or overflow.
	ErrCorrupt = Error("varint: truncated or overlong value")
	// ErrTooMany reports a declared count above the caller's limit.
	ErrTooMany = Error("varint: declared count exceeds limit")
	// ErrUnsorted rejects postings that are not strictly increasing.
	ErrUnsorted = Error("varint: postings must be strictly increasing")
)

// ZigZag maps signed to unsigned so small magnitudes stay small.
func ZigZag(v int64) uint64 { return uint64(v<<1) ^ uint64(v>>63) }

// UnZigZag reverses ZigZag.
func UnZigZag(u uint64) int64 { return int64(u>>1) ^ -int64(u&1) }

// EncodePostings writes count then deltas of a strictly increasing list.
func EncodePostings(ids []uint32) ([]byte, error) {
	out := binary.AppendUvarint(nil, uint64(len(ids)))
	var prev uint32
	for i, id := range ids {
		if i > 0 && id <= prev {
			return nil, ErrUnsorted
		}
		out = binary.AppendUvarint(out, uint64(id-prev))
		prev = id
	}
	return out, nil
}

// DecodePostings reverses EncodePostings, refusing lists over maxCount.
func DecodePostings(b []byte, maxCount int) ([]uint32, error) {
	n, k := binary.Uvarint(b)
	if k <= 0 {
		return nil, ErrCorrupt
	}
	if n > uint64(maxCount) {
		return nil, ErrTooMany
	}
	b = b[k:]
	ids := make([]uint32, 0, n)
	var cur uint64
	for range n {
		d, k := binary.Uvarint(b)
		if k <= 0 {
			return nil, ErrCorrupt
		}
		cur += d
		if cur > 0xFFFFFFFF {
			return nil, ErrCorrupt
		}
		ids = append(ids, uint32(cur))
		b = b[k:]
	}
	return ids, nil
}
