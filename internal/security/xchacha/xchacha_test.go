package xchacha_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/xchacha"
)

// gcm is a stdlib stand-in factory; production uses xcrypto.NewX.
func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func TestFraming(t *testing.T) {
	s, err := xchacha.New(gcm, bytes.Repeat([]byte{1}, 32), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ct, _ := s.Seal([]byte("backup chunk"), []byte("obj-9"))
	if pt, err := s.Open(ct, []byte("obj-9")); err != nil || string(pt) != "backup chunk" {
		t.Fatal("round trip failed")
	}
	if _, err := s.Open(ct[:5], nil); !errors.Is(err, xchacha.ErrOpen) {
		t.Fatal("truncated input must fail cleanly")
	}
}

// ExampleSealer encrypts independent files with stateless random nonces.
func ExampleSealer() {
	s, _ := xchacha.New(gcm /* xcrypto.NewX */, bytes.Repeat([]byte{9}, 32), rand.Reader)
	a, _ := s.Seal([]byte("same"), nil)
	b, _ := s.Seal([]byte("same"), nil)
	fmt.Println(bytes.Equal(a, b))
	// Output: false
}
