package shamir_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/shamir"
)

func TestAnyKOfN(t *testing.T) {
	g := shamir.New(rand.Reader)
	secret := []byte("root-ca-unseal-key-32-bytes!!!!!")
	shares, err := g.Split(secret, 5, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, combo := range [][]int{{0, 1, 2}, {0, 2, 4}, {1, 3, 4}, {4, 2, 0, 1}} {
		var pick [][]byte
		for _, i := range combo {
			pick = append(pick, shares[i])
		}
		got, err := g.Combine(pick)
		if err != nil || !bytes.Equal(got, secret) {
			t.Fatalf("combo %v: %q %v", combo, got, err)
		}
	}
	two, _ := g.Combine(shares[:2]) // below threshold: wrong (and uninformative)
	if bytes.Equal(two, secret) {
		t.Fatal("k-1 shares must not reconstruct")
	}
}

func TestValidation(t *testing.T) {
	g := shamir.New(rand.Reader)
	if _, err := g.Split([]byte("x"), 2, 3); !errors.Is(err, shamir.ErrParams) {
		t.Fatal("threshold > parts must fail")
	}
	s, _ := g.Split([]byte("x"), 3, 2)
	if _, err := g.Combine([][]byte{s[0], s[0]}); !errors.Is(err, shamir.ErrShares) {
		t.Fatal("duplicate shares must fail")
	}
}

// ExampleGF256 splits a break-glass key across five custodians.
func ExampleGF256() {
	var sp shamir.Splitter = shamir.New(rand.Reader) // openbaoshamir.New() in production
	shares, _ := sp.Split([]byte("break-glass"), 5, 3)
	fmt.Println(len(shares), len(shares[0]))
	key, _ := sp.Combine([][]byte{shares[4], shares[1], shares[3]})
	fmt.Println(string(key))
	// Output:
	// 5 12
	// break-glass
}
