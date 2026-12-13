package rsyncdelta_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/rsyncdelta"
)

func randomBytes(n int, seed uint64) []byte {
	r := rand.New(rand.NewPCG(seed, seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

func TestEditInTheMiddle(t *testing.T) {
	base := randomBytes(1<<20, 1)
	target := append(append(append([]byte{}, base[:500_000]...), []byte("patched firmware section")...), base[500_100:]...)
	ops := rsyncdelta.Delta(rsyncdelta.Sign(base, 2048), target)
	got, err := rsyncdelta.Apply(base, 2048, ops)
	if err != nil || !bytes.Equal(got, target) {
		t.Fatalf("rebuild failed: %v", err)
	}
	if lit := rsyncdelta.LiteralBytes(ops); lit > 3*2048 {
		t.Fatalf("sent %d literal bytes for a 24-byte edit", lit)
	}
}

func FuzzDeltaRebuilds(f *testing.F) {
	f.Add([]byte("hello world, hello rsync"), []byte("hello brave world, hello rsync!"))
	f.Fuzz(func(t *testing.T, base, target []byte) {
		ops := rsyncdelta.Delta(rsyncdelta.Sign(base, 4), target)
		got, err := rsyncdelta.Apply(base, 4, ops)
		if err != nil || !bytes.Equal(got, target) {
			t.Fatalf("rebuild mismatch: %v", err)
		}
	})
}

// ExampleDelta pushes an updated image to a branch site over a slow link.
func ExampleDelta() {
	old := randomBytes(256<<10, 9)
	updated := append(append([]byte{}, old...), []byte("v2.1 changelog")...)
	sig := rsyncdelta.Sign(old, 4096) // sent by the branch site
	ops := rsyncdelta.Delta(sig, updated)
	fmt.Println("transfer", rsyncdelta.LiteralBytes(ops), "of", len(updated), "bytes")
	// Output: transfer 14 of 262158 bytes
}
