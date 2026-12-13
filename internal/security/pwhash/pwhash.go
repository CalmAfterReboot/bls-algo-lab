// Package pwhash stores passwords as Argon2id PHC strings.
//
// Argon2id is memory-hard: each guess must fill MemoryKiB of RAM, which makes
// GPU/ASIC cracking expensive. The same property makes /login a memory-DoS
// target, so Hasher caps concurrent hashes with a context-aware semaphore.
//
// The Go standard library has no Argon2, so the key-derivation function is a
// dependency: adapters/xargon2 supplies golang.org/x/crypto/argon2.IDKey.
// This package owns parameters, salts, the PHC encoding, constant-time
// verification and rehash-on-login.
package pwhash

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports unsafe or invalid parameters.
	ErrConfig = Error("pwhash: invalid config")
	// ErrFormat reports a malformed encoded hash.
	ErrFormat = Error("pwhash: malformed hash")
)

// KDF has the exact signature of golang.org/x/crypto/argon2.IDKey.
type KDF func(password, salt []byte, time, memoryKiB uint32, threads uint8, keyLen uint32) []byte

// Params are Argon2id cost parameters.
type Params struct {
	Time      uint32
	MemoryKiB uint32
	Threads   uint8
	SaltLen   uint32
	KeyLen    uint32
}

// OWASPMinimum is the OWASP Password Storage Cheat Sheet baseline:
// Argon2id, 19 MiB, 2 iterations, parallelism 1.
func OWASPMinimum() Params {
	return Params{Time: 2, MemoryKiB: 19 * 1024, Threads: 1, SaltLen: 16, KeyLen: 32}
}

func (p Params) validate() error {
	if p.Time < 1 || p.Threads < 1 || p.MemoryKiB < 8*uint32(p.Threads) || p.SaltLen < 16 || p.KeyLen < 16 {
		return ErrConfig
	}
	return nil
}

// Hasher hashes and verifies passwords. It is safe for concurrent use.
type Hasher struct {
	kdf    KDF
	params Params
	salt   io.Reader
	sem    chan struct{}
}

// New wires the KDF, current parameters, a salt source (crypto/rand.Reader in
// production) and the maximum number of hashes allowed to run at once.
func New(kdf KDF, p Params, salt io.Reader, maxConcurrent int) (*Hasher, error) {
	if kdf == nil || salt == nil || maxConcurrent < 1 {
		return nil, ErrConfig
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return &Hasher{kdf: kdf, params: p, salt: salt, sem: make(chan struct{}, maxConcurrent)}, nil
}

// Hash returns $argon2id$v=19$m=…,t=…,p=…$salt$hash.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, h.params.SaltLen)
	if _, err := io.ReadFull(h.salt, salt); err != nil {
		return "", fmt.Errorf("pwhash: salt: %w", err)
	}
	key, err := h.derive(ctx, password, salt, h.params)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		h.params.MemoryKiB, h.params.Time, h.params.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify checks password against encoded in constant time. needsRehash is
// true when the stored parameters differ from the current ones, so the
// caller can upgrade the hash right after a successful login.
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (ok, needsRehash bool, err error) {
	p, salt, want, err := parse(encoded)
	if err != nil {
		return false, false, err
	}
	got, err := h.derive(ctx, password, salt, p)
	if err != nil {
		return false, false, err
	}
	ok = subtle.ConstantTimeCompare(got, want) == 1
	return ok, ok && p != h.params, nil
}

func (h *Hasher) derive(ctx context.Context, pw string, salt []byte, p Params) ([]byte, error) {
	select {
	case h.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-h.sem }()
	return h.kdf([]byte(pw), salt, p.Time, p.MemoryKiB, p.Threads, p.KeyLen), nil
}

func parse(s string) (Params, []byte, []byte, error) {
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return Params{}, nil, nil, ErrFormat
	}
	var p Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.MemoryKiB, &p.Time, &p.Threads); err != nil {
		return Params{}, nil, nil, ErrFormat
	}
	b64 := base64.RawStdEncoding
	salt, err1 := b64.DecodeString(parts[4])
	key, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return Params{}, nil, nil, ErrFormat
	}
	p.SaltLen, p.KeyLen = uint32(len(salt)), uint32(len(key))
	if p.validate() != nil {
		return Params{}, nil, nil, ErrFormat
	}
	return p, salt, key, nil
}
