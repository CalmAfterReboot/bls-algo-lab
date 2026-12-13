package aesgcm_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/aesgcm"
)

func key() []byte { return bytes.Repeat([]byte{7}, 32) }

func TestRoundTripAndAADBinding(t *testing.T) {
	s, err := aesgcm.New(key(), 0)
	if err != nil {
		t.Fatal(err)
	}
	ct, _ := s.Seal([]byte("NI number"), []byte("pupils|row-17"))
	if len(ct) != len("NI number")+s.Overhead() || s.Overhead() != 28 {
		t.Fatalf("overhead %d", s.Overhead())
	}
	if pt, err := s.Open(ct, []byte("pupils|row-17")); err != nil || string(pt) != "NI number" {
		t.Fatal("round trip failed")
	}
	if _, err := s.Open(ct, []byte("pupils|row-18")); !errors.Is(err, aesgcm.ErrOpen) {
		t.Fatal("ciphertext moved to another row must fail")
	}
	ct[len(ct)-1] ^= 1
	if _, err := s.Open(ct, []byte("pupils|row-17")); !errors.Is(err, aesgcm.ErrOpen) {
		t.Fatal("tampering must fail")
	}
}

func TestNoncesDifferAndBudget(t *testing.T) {
	s, _ := aesgcm.New(key(), 2)
	a, _ := s.Seal([]byte("x"), nil)
	b, _ := s.Seal([]byte("x"), nil)
	if bytes.Equal(a[:12], b[:12]) {
		t.Fatal("nonce reused")
	}
	if _, err := s.Seal([]byte("x"), nil); !errors.Is(err, aesgcm.ErrKeyExhausted) {
		t.Fatal("budget must be enforced")
	}
	if _, err := aesgcm.New(make([]byte, 16), 0); !errors.Is(err, aesgcm.ErrKeySize) {
		t.Fatal("AES-128 key must be rejected")
	}
}

// ExampleSealer encrypts a sensitive column, binding it to table and row.
func ExampleSealer() {
	col, _ := aesgcm.New(key(), 0) // key from keyderive or envelope in practice
	aad := []byte("staff|id=42|tenant=trust-a")
	stored, _ := col.Seal([]byte("1985-04-12"), aad)
	dob, err := col.Open(stored, aad)
	fmt.Println(string(dob), err)
	// Output: 1985-04-12 <nil>
}
