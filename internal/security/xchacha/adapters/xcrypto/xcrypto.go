// Package xcrypto supplies XChaCha20-Poly1305 from golang.org/x/crypto.
//
// Verified against golang.org/x/crypto v0.59.0 source:
// chacha20poly1305/xchacha20poly1305.go:24 NewX(key []byte) (cipher.AEAD, error)
// and chacha20poly1305.go:28 NonceSizeX = 24.
package xcrypto

import (
	"crypto/cipher"

	"golang.org/x/crypto/chacha20poly1305"
)

// NewX matches xchacha.Factory.
func NewX(key []byte) (cipher.AEAD, error) { return chacha20poly1305.NewX(key) }
