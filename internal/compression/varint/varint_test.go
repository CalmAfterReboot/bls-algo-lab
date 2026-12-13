package varint_test

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/varint"
)

func TestZigZagMatchesStdlib(t *testing.T) {
	for _, v := range []int64{0, -1, 1, -2, 2, 1 << 40, -(1 << 62)} {
		if varint.UnZigZag(varint.ZigZag(v)) != v {
			t.Fatalf("round trip %d", v)
		}
		a := binary.AppendVarint(nil, v)
		b := binary.AppendUvarint(nil, varint.ZigZag(v))
		if !slices.Equal(a, b) {
			t.Fatalf("binary.PutVarint is ZigZag+Uvarint: %d", v)
		}
	}
	if len(binary.AppendUvarint(nil, uint64(1<<64-1))) != 10 || len(binary.AppendVarint(nil, -1)) != 1 {
		t.Fatal("size claims")
	}
}

func TestPostingsGuards(t *testing.T) {
	if _, err := varint.EncodePostings([]uint32{5, 5}); !errors.Is(err, varint.ErrUnsorted) {
		t.Fatal("duplicates must be rejected")
	}
	b, _ := varint.EncodePostings([]uint32{1, 2, 3})
	if _, err := varint.DecodePostings(b, 2); !errors.Is(err, varint.ErrTooMany) {
		t.Fatal("count cap")
	}
	if _, err := varint.DecodePostings(b[:2], 10); !errors.Is(err, varint.ErrCorrupt) {
		t.Fatal("truncation")
	}
	if _, err := varint.DecodePostings([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x01}, 10); !errors.Is(err, varint.ErrCorrupt) {
		t.Fatal("overlong varint")
	}
}

// ExampleEncodePostings shrinks a SIEM term's document list.
func ExampleEncodePostings() {
	ids := []uint32{1_000_000, 1_000_003, 1_000_004, 1_000_010, 1_000_200}
	b, _ := varint.EncodePostings(ids)
	back, _ := varint.DecodePostings(b, 1_000_000)
	fmt.Println(len(ids)*4, "->", len(b), "bytes", slices.Equal(ids, back))
	// Output: 20 -> 9 bytes true
}

// FuzzDecodePostings: arbitrary bytes must never panic or exceed maxCount,
// and anything that decodes must re-encode to the same IDs.
func FuzzDecodePostings(f *testing.F) {
	seed, _ := varint.EncodePostings([]uint32{3, 7, 300, 70000})
	f.Add(seed)
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	f.Fuzz(func(t *testing.T, b []byte) {
		ids, err := varint.DecodePostings(b, 1000)
		if err != nil {
			return
		}
		if len(ids) > 1000 {
			t.Fatalf("decoded %d ids past the cap", len(ids))
		}
		again, err := varint.EncodePostings(ids)
		if err != nil {
			return // e.g. not strictly increasing
		}
		back, err := varint.DecodePostings(again, 1000)
		if err != nil || !slices.Equal(back, ids) {
			t.Fatalf("round trip: %v -> %v (%v)", ids, back, err)
		}
	})
}
