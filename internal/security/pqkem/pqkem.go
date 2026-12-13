// Package pqkem is a hybrid post-quantum key encapsulation: X25519 plus
// ML-KEM-768 (FIPS 203, crypto/mlkem since Go 1.24), combined with HKDF.
//
// "Harvest now, decrypt later" means traffic recorded today could be decrypted
// once large quantum computers exist; ML-KEM resists that. ML-KEM is also
// young, so a hybrid keeps X25519 in the mix: an attacker must break BOTH to
// recover the key. The combiner hashes both shared secrets together with the
// full ciphertext and recipient public key, binding the result to this
// exchange. For TLS you do not need this package: Go 1.24+ crypto/tls already
// offers X25519MLKEM768 first by default. Use it for application-level
// encryption of long-retention archives or agent channels.
package pqkem

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrFormat reports a public key or ciphertext of the wrong length.
const ErrFormat = Error("pqkem: malformed key or ciphertext")

// Sizes of the wire values.
const (
	x25519Len        = 32
	PublicKeySize    = x25519Len + mlkem.EncapsulationKeySize768 // 32 + 1184
	CiphertextSize   = x25519Len + mlkem.CiphertextSize768
	SharedSecretSize = 32
)

// Recipient holds both private keys.
type Recipient struct {
	x  *ecdh.PrivateKey
	pq *mlkem.DecapsulationKey768
}

// NewRecipient generates a fresh hybrid key pair.
func NewRecipient() (*Recipient, error) {
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("pqkem: %w", err)
	}
	pq, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, fmt.Errorf("pqkem: %w", err)
	}
	return &Recipient{x: x, pq: pq}, nil
}

// PublicKey returns X25519 public key || ML-KEM-768 encapsulation key.
func (r *Recipient) PublicKey() []byte {
	return append(r.x.PublicKey().Bytes(), r.pq.EncapsulationKey().Bytes()...)
}

// Encapsulate creates a shared secret for the holder of pub.
func Encapsulate(pub []byte) (shared, ciphertext []byte, err error) {
	if len(pub) != PublicKeySize {
		return nil, nil, ErrFormat
	}
	xPub, err := ecdh.X25519().NewPublicKey(pub[:x25519Len])
	if err != nil {
		return nil, nil, fmt.Errorf("pqkem: %w", err)
	}
	ek, err := mlkem.NewEncapsulationKey768(pub[x25519Len:])
	if err != nil {
		return nil, nil, fmt.Errorf("pqkem: %w", err)
	}
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("pqkem: %w", err)
	}
	xs, err := eph.ECDH(xPub)
	if err != nil {
		return nil, nil, fmt.Errorf("pqkem: %w", err)
	}
	pqs, pqct := ek.Encapsulate() // (sharedKey, ciphertext)
	ct := append(eph.PublicKey().Bytes(), pqct...)
	k, err := combine(pqs, xs, ct, pub)
	return k, ct, err
}

// Decapsulate recovers the shared secret.
func (r *Recipient) Decapsulate(ct []byte) ([]byte, error) {
	if len(ct) != CiphertextSize {
		return nil, ErrFormat
	}
	ephPub, err := ecdh.X25519().NewPublicKey(ct[:x25519Len])
	if err != nil {
		return nil, fmt.Errorf("pqkem: %w", err)
	}
	xs, err := r.x.ECDH(ephPub)
	if err != nil {
		return nil, fmt.Errorf("pqkem: %w", err)
	}
	pqs, err := r.pq.Decapsulate(ct[x25519Len:])
	if err != nil {
		return nil, fmt.Errorf("pqkem: %w", err)
	}
	return combine(pqs, xs, ct, r.PublicKey())
}

func combine(pqShared, xShared, ct, pub []byte) ([]byte, error) {
	ikm := append(append([]byte{}, pqShared...), xShared...)
	info := "pqkem-x25519-mlkem768-v1" + string(ct) + string(pub)
	return hkdf.Key(sha256.New, ikm, nil, info, SharedSecretSize)
}
