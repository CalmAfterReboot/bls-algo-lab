// Package envelope implements envelope encryption: data is encrypted locally
// with a fresh data-encryption key (DEK), and only the 32-byte DEK is
// encrypted ("wrapped") by a key-encryption key (KEK) that never leaves a
// KMS or HSM.
//
// Bulk data never travels to the KMS (avoiding its payload and rate limits),
// every decrypt still needs one audited KMS unwrap, and rotating the KEK only
// re-wraps the small DEK; terabytes of ciphertext are untouched. AAD binds
// ciphertext to its context (tenant, object ID) but deliberately not to the
// wrapped DEK, otherwise Rewrap would invalidate the ciphertext.
//
// KeyWrapper is the port; LocalKEK is an in-process implementation for tests
// and development. A cloud KMS adapter (Azure Key Vault, AWS KMS) implements
// the same two methods. No cloud adapter is included: the Azure azkeys
// WrapKey/UnwrapKey signatures were not verified in this build.
package envelope

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"io"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrUnknownKEK is returned when a KEK ID is not available.
	ErrUnknownKEK = Error("envelope: unknown KEK")
	// ErrOpen reports a failed authentication.
	ErrOpen = Error("envelope: authentication failed")
)

// KeyWrapper wraps and unwraps DEKs under a KEK.
type KeyWrapper interface {
	Wrap(ctx context.Context, dek []byte) (wrapped []byte, kekID string, err error)
	Unwrap(ctx context.Context, wrapped []byte, kekID string) ([]byte, error)
}

// Envelope is what gets stored.
type Envelope struct {
	KEKID      string
	WrappedDEK []byte
	Ciphertext []byte // nonce||ct||tag
}

// Sealer encrypts payloads.
type Sealer struct {
	kw  KeyWrapper
	rnd io.Reader
}

// New wires the KMS port and an entropy source (crypto/rand.Reader).
func New(kw KeyWrapper, rnd io.Reader) *Sealer { return &Sealer{kw: kw, rnd: rnd} }

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(b)
}

// Seal encrypts plaintext under a new DEK bound to aad.
func (s *Sealer) Seal(ctx context.Context, plaintext, aad []byte) (Envelope, error) {
	dek := make([]byte, 32)
	defer clear(dek)
	if _, err := io.ReadFull(s.rnd, dek); err != nil {
		return Envelope{}, fmt.Errorf("envelope: dek: %w", err)
	}
	aead, err := gcm(dek)
	if err != nil {
		return Envelope{}, fmt.Errorf("envelope: %w", err)
	}
	wrapped, kekID, err := s.kw.Wrap(ctx, dek)
	if err != nil {
		return Envelope{}, fmt.Errorf("envelope: wrap: %w", err)
	}
	return Envelope{KEKID: kekID, WrappedDEK: wrapped, Ciphertext: aead.Seal(nil, nil, plaintext, aad)}, nil
}

// Open unwraps the DEK and decrypts.
func (s *Sealer) Open(ctx context.Context, e Envelope, aad []byte) ([]byte, error) {
	dek, err := s.kw.Unwrap(ctx, e.WrappedDEK, e.KEKID)
	if err != nil {
		return nil, fmt.Errorf("envelope: unwrap: %w", err)
	}
	defer clear(dek)
	aead, err := gcm(dek)
	if err != nil {
		return nil, fmt.Errorf("envelope: %w", err)
	}
	pt, err := aead.Open(nil, nil, e.Ciphertext, aad)
	if err != nil {
		return nil, ErrOpen
	}
	return pt, nil
}

// Rewrap moves an envelope to the wrapper's current KEK without touching the
// ciphertext.
func (s *Sealer) Rewrap(ctx context.Context, e Envelope) (Envelope, error) {
	dek, err := s.kw.Unwrap(ctx, e.WrappedDEK, e.KEKID)
	if err != nil {
		return Envelope{}, fmt.Errorf("envelope: unwrap: %w", err)
	}
	defer clear(dek)
	wrapped, kekID, err := s.kw.Wrap(ctx, dek)
	if err != nil {
		return Envelope{}, fmt.Errorf("envelope: wrap: %w", err)
	}
	return Envelope{KEKID: kekID, WrappedDEK: wrapped, Ciphertext: e.Ciphertext}, nil
}

// LocalKEK is an in-memory KeyWrapper holding versioned KEKs; the newest
// version wraps, every retained version unwraps.
type LocalKEK struct {
	mu      sync.RWMutex
	current string
	keys    map[string]cipher.AEAD
}

// NewLocalKEK starts with one KEK version.
func NewLocalKEK(id string, kek []byte) (*LocalKEK, error) {
	l := &LocalKEK{keys: map[string]cipher.AEAD{}}
	return l, l.Rotate(id, kek)
}

// Rotate adds a new KEK version and makes it current.
func (l *LocalKEK) Rotate(id string, kek []byte) error {
	a, err := gcm(kek)
	if err != nil {
		return fmt.Errorf("envelope: kek: %w", err)
	}
	l.mu.Lock()
	l.keys[id], l.current = a, id
	l.mu.Unlock()
	return nil
}

// Retire removes an old version once nothing references it.
func (l *LocalKEK) Retire(id string) {
	l.mu.Lock()
	if id != l.current {
		delete(l.keys, id)
	}
	l.mu.Unlock()
}

// Wrap implements KeyWrapper.
func (l *LocalKEK) Wrap(_ context.Context, dek []byte) ([]byte, string, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.keys[l.current].Seal(nil, nil, dek, []byte(l.current)), l.current, nil
}

// Unwrap implements KeyWrapper.
func (l *LocalKEK) Unwrap(_ context.Context, wrapped []byte, kekID string) ([]byte, error) {
	l.mu.RLock()
	a, ok := l.keys[kekID]
	l.mu.RUnlock()
	if !ok {
		return nil, ErrUnknownKEK
	}
	dek, err := a.Open(nil, nil, wrapped, []byte(kekID))
	if err != nil {
		return nil, ErrOpen
	}
	return dek, nil
}
