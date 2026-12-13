package merkle_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/merkle"
)

func TestEveryProofVerifiesForManySizes(t *testing.T) {
	for size := 1; size <= 33; size++ {
		l := merkle.NewLog()
		for i := range size {
			l.Append(fmt.Appendf(nil, "event-%d", i))
		}
		root := l.Root()
		for i := range size {
			proof, err := l.InclusionProof(uint64(i))
			if err != nil {
				t.Fatal(err)
			}
			leaf := merkle.LeafHash(fmt.Appendf(nil, "event-%d", i))
			if !merkle.VerifyInclusion(uint64(i), uint64(size), leaf, proof, root) {
				t.Fatalf("size %d index %d failed", size, i)
			}
			wrong := merkle.LeafHash([]byte("forged"))
			if merkle.VerifyInclusion(uint64(i), uint64(size), wrong, proof, root) {
				t.Fatalf("forged leaf accepted at size %d index %d", size, i)
			}
		}
	}
}

func TestInteriorNodeCannotPoseAsLeaf(t *testing.T) {
	l := merkle.NewLog()
	l.Append([]byte("a"))
	l.Append([]byte("b"))
	root := l.Root()
	// Without domain separation, H(a||b) as a leaf would equal the root.
	a, b := merkle.LeafHash([]byte("a")), merkle.LeafHash([]byte("b"))
	fake := merkle.LeafHash(append(a[:], b[:]...))
	if fake == root {
		t.Fatal("leaf/node prefixes must differ")
	}
}

// ExampleLog makes an audit log tamper-evident: an auditor holding only the
// published root verifies that one entry is included.
func ExampleLog() {
	audit := merkle.NewLog()
	for _, e := range []string{"login alice", "role grant bob GlobalAdmin", "logout alice"} {
		audit.Append([]byte(e))
	}
	root := audit.Root() // publish or sign this (see signing)
	proof, _ := audit.InclusionProof(1)
	ok := merkle.VerifyInclusion(1, audit.Size(), merkle.LeafHash([]byte("role grant bob GlobalAdmin")), proof, root)
	fmt.Println(ok, len(proof))
	// Output: true 2
}
