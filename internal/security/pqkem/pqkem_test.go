package pqkem_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/pqkem"
)

func TestHybridRoundTrip(t *testing.T) {
	r, err := pqkem.NewRecipient()
	if err != nil {
		t.Fatal(err)
	}
	pub := r.PublicKey()
	if len(pub) != 32+1184 {
		t.Fatalf("public key %d bytes", len(pub))
	}
	k1, ct, err := pqkem.Encapsulate(pub)
	if err != nil {
		t.Fatal(err)
	}
	k2, err := r.Decapsulate(ct)
	if err != nil || !bytes.Equal(k1, k2) {
		t.Fatalf("shared secrets differ: %v", err)
	}
	ct[40] ^= 1 // corrupt the ML-KEM half: implicit rejection yields a different key
	k3, err := r.Decapsulate(ct)
	if err != nil || bytes.Equal(k1, k3) {
		t.Fatal("tampered ciphertext must not reproduce the key")
	}
	if _, _, err := pqkem.Encapsulate(pub[:10]); !errors.Is(err, pqkem.ErrFormat) {
		t.Fatal("short key must be rejected")
	}
}

// ExampleEncapsulate wraps an archive key for long-term storage.
func ExampleEncapsulate() {
	archiveOwner, _ := pqkem.NewRecipient()
	shared, ct, _ := pqkem.Encapsulate(archiveOwner.PublicKey())
	// shared is used as an AES-256-GCM key; ct is stored next to the archive.
	again, _ := archiveOwner.Decapsulate(ct)
	fmt.Println(len(shared), bytes.Equal(shared, again))
	// Output: 32 true
}
