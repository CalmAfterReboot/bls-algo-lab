// Package xchacha seals messages with an AEAD whose nonce is drawn at random
// on every call, the pattern XChaCha20-Poly1305 was designed for.
//
// ChaCha20-Poly1305 is an ARX cipher (add-rotate-xor): constant-time in pure
// software, fast on CPUs without AES-NI. Its standard 96-bit nonce is too short
// for random nonces at high volume (birthday collisions); XChaCha20 extends
// the nonce to 192 bits via HChaCha20 so random nonces are safe without a
// counter. The cipher is not in the standard library: adapters/xcrypto supplies
// golang.org/x/crypto/chacha20poly1305.NewX. Sealer works with any
// cipher.AEAD factory, so tests use stdlib AES-GCM to exercise the framing.
package xchacha

import (
	"crypto/cipher"
	"fmt"
	"io"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports a nil factory or entropy source.
	ErrConfig = Error("xchacha: invalid config")
	// ErrOpen reports failed authentication or a truncated message.
	ErrOpen = Error("xchacha: message authentication failed")
)

// Factory builds an AEAD for a key, e.g. chacha20poly1305.NewX.
type Factory func(key []byte) (cipher.AEAD, error)

// Sealer prepends a fresh random nonce to every ciphertext.
type Sealer struct {
	aead    cipher.AEAD
	entropy io.Reader
}

// New builds a Sealer; entropy is crypto/rand.Reader in production.
func New(f Factory, key []byte, entropy io.Reader) (*Sealer, error) {
	if f == nil || entropy == nil {
		return nil, ErrConfig
	}
	aead, err := f(key)
	if err != nil {
		return nil, fmt.Errorf("xchacha: %w", err)
	}
	return &Sealer{aead: aead, entropy: entropy}, nil
}

// NonceSize reports the AEAD nonce length (24 for XChaCha20-Poly1305).
func (s *Sealer) NonceSize() int { return s.aead.NonceSize() }

// Seal returns nonce||ciphertext||tag.
func (s *Sealer) Seal(plaintext, aad []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(plaintext)+s.aead.Overhead())
	if _, err := io.ReadFull(s.entropy, nonce); err != nil {
		return nil, fmt.Errorf("xchacha: nonce: %w", err)
	}
	return s.aead.Seal(nonce, nonce, plaintext, aad), nil
}

// Open splits the nonce and authenticates.
func (s *Sealer) Open(sealed, aad []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return nil, ErrOpen
	}
	pt, err := s.aead.Open(nil, sealed[:n], sealed[n:], aad)
	if err != nil {
		return nil, ErrOpen
	}
	return pt, nil
}
