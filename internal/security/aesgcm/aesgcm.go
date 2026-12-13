// Package aesgcm seals records with AES-256-GCM, binding each ciphertext to
// its context with associated data (AAD).
//
// GCM is CTR-mode encryption plus a GHASH authenticator. Reusing a nonce under
// one key leaks the XOR of the plaintexts and the authentication key, so this
// package never handles nonces: cipher.NewGCMWithRandomNonce (Go 1.24+)
// generates a random 96-bit nonce per Seal and prepends it. Go's docs say a key
// MUST NOT encrypt more than 2^32 messages that way; Sealer enforces a budget
// so callers rotate keys before reaching it.
//
// AAD (for example "table|row-id|tenant") is authenticated but not encrypted:
// copying a ciphertext into another row makes Open fail.
package aesgcm

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"sync/atomic"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrKeySize rejects keys that are not 32 bytes.
	ErrKeySize = Error("aesgcm: key must be 32 bytes (AES-256)")
	// ErrKeyExhausted means the per-key message budget is spent: rotate.
	ErrKeyExhausted = Error("aesgcm: key message budget exhausted; rotate key")
	// ErrOpen reports a failed authentication (tampering, wrong key or AAD).
	ErrOpen = Error("aesgcm: message authentication failed")
)

// MaxMessages is the random-nonce limit stated in Go's crypto/cipher docs.
const MaxMessages = 1 << 32

// Sealer encrypts and decrypts with one key. Safe for concurrent use.
type Sealer struct {
	aead   cipher.AEAD
	budget uint64
	used   atomic.Uint64
}

// New builds a Sealer. budget <= 0 means MaxMessages.
func New(key []byte, budget uint64) (*Sealer, error) {
	if len(key) != 32 {
		return nil, ErrKeySize
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aesgcm: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("aesgcm: %w", err)
	}
	if budget == 0 || budget > MaxMessages {
		budget = MaxMessages
	}
	return &Sealer{aead: aead, budget: budget}, nil
}

// Seal returns nonce||ciphertext||tag.
func (s *Sealer) Seal(plaintext, aad []byte) ([]byte, error) {
	if s.used.Add(1) > s.budget {
		return nil, ErrKeyExhausted
	}
	return s.aead.Seal(nil, nil, plaintext, aad), nil
}

// Open authenticates and decrypts.
func (s *Sealer) Open(sealed, aad []byte) ([]byte, error) {
	pt, err := s.aead.Open(nil, nil, sealed, aad)
	if err != nil {
		return nil, ErrOpen
	}
	return pt, nil
}

// Overhead is the bytes Seal adds (12-byte nonce + 16-byte tag = 28).
func (s *Sealer) Overhead() int { return s.aead.Overhead() }
