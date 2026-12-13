// Package signing signs and verifies build attestations with Ed25519
// (RFC 8032).
//
// Ed25519 signatures are deterministic: the per-signature nonce is derived by
// hashing the private key and message, so a weak RNG at signing time cannot
// leak the key (the classic ECDSA failure). Keys are 32 bytes and signatures
// 64 bytes.
//
// The signer is a crypto.Signer, so an HSM- or KMS-backed key plugs in exactly
// like an in-memory ed25519.PrivateKey. Messages are domain-separated with a
// context prefix so a signature over an attestation can never be replayed as
// a signature over something else.
package signing

import (
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrKeyType rejects non-Ed25519 signers.
	ErrKeyType = Error("signing: signer must hold an Ed25519 key")
	// ErrUntrusted is returned for unknown key IDs.
	ErrUntrusted = Error("signing: untrusted key id")
	// ErrBadSignature is returned when verification fails.
	ErrBadSignature = Error("signing: bad signature")
)

const domain = "sysalgo-attestation-v1\x00"

// Attestation says "subject at digest was built by keyID".
type Attestation struct {
	Subject   string // e.g. ghcr.io/org/api
	Digest    string // e.g. sha256:...
	KeyID     string
	Signature []byte
}

func message(subject, digest string) []byte {
	return []byte(domain + subject + "\x00" + digest)
}

// KeyID is a short fingerprint of a public key.
func KeyID(pub ed25519.PublicKey) string {
	s := sha256.Sum256(pub)
	return hex.EncodeToString(s[:8])
}

// Attestor signs attestations.
type Attestor struct {
	signer crypto.Signer
	keyID  string
}

// NewAttestor accepts any crypto.Signer holding an Ed25519 key.
func NewAttestor(s crypto.Signer) (*Attestor, error) {
	pub, ok := s.Public().(ed25519.PublicKey)
	if !ok {
		return nil, ErrKeyType
	}
	return &Attestor{signer: s, keyID: KeyID(pub)}, nil
}

// Attest signs subject@digest. Ed25519 signs the message itself, so the hash
// option must be crypto.Hash(0).
func (a *Attestor) Attest(subject, digest string) (Attestation, error) {
	sig, err := a.signer.Sign(nil, message(subject, digest), crypto.Hash(0))
	if err != nil {
		return Attestation{}, fmt.Errorf("signing: %w", err)
	}
	return Attestation{Subject: subject, Digest: digest, KeyID: a.keyID, Signature: sig}, nil
}

// Verifier holds trusted public keys by ID.
type Verifier struct{ keys map[string]ed25519.PublicKey }

// NewVerifier trusts the given keys.
func NewVerifier(pubs ...ed25519.PublicKey) *Verifier {
	v := &Verifier{keys: make(map[string]ed25519.PublicKey, len(pubs))}
	for _, p := range pubs {
		v.keys[KeyID(p)] = p
	}
	return v
}

// Verify checks an attestation against the trusted keys.
func (v *Verifier) Verify(a Attestation) error {
	pub, ok := v.keys[a.KeyID]
	if !ok {
		return ErrUntrusted
	}
	if !ed25519.Verify(pub, message(a.Subject, a.Digest), a.Signature) {
		return ErrBadSignature
	}
	return nil
}
