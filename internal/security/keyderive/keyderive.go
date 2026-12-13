// Package keyderive derives independent, domain-separated subkeys from one
// high-entropy master secret with HKDF (RFC 5869, crypto/hkdf since Go 1.24).
//
// HKDF-Extract concentrates the master's entropy into a pseudorandom key;
// HKDF-Expand stretches it into output bound to an "info" label. Different
// labels give cryptographically independent keys, so the encryption key for
// tenant A cannot be related to tenant B's key or to the MAC key.
//
// The info string is length-prefixed so "ab"+"c" and "a"+"bc" can never
// collide, and purposes come from a fixed allowlist so a caller cannot invent
// one at run time.
package keyderive

import (
	"crypto/hkdf"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports a short master secret or empty purposes.
	ErrConfig = Error("keyderive: invalid config")
	// ErrPurpose reports a purpose that is not on the allowlist.
	ErrPurpose = Error("keyderive: unknown purpose")
)

// Deriver derives subkeys. It holds no mutable state and is safe for concurrent use.
type Deriver struct {
	master, salt []byte
	app          string
	purposes     map[string]int // purpose -> key length
}

// New takes a master secret of at least 32 bytes (from a KMS or secret store),
// an optional salt, an application label and the allowed purposes with their
// key lengths.
func New(master, salt []byte, app string, purposes map[string]int) (*Deriver, error) {
	if len(master) < 32 || app == "" || len(purposes) == 0 {
		return nil, ErrConfig
	}
	p := make(map[string]int, len(purposes))
	for k, n := range purposes {
		if k == "" || n < 16 || n > 255*sha256.Size {
			return nil, ErrConfig
		}
		p[k] = n
	}
	return &Deriver{master: append([]byte(nil), master...), salt: append([]byte(nil), salt...), app: app, purposes: p}, nil
}

// Key derives the subkey for purpose and scope (for example a tenant ID).
func (d *Deriver) Key(purpose, scope string) ([]byte, error) {
	n, ok := d.purposes[purpose]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrPurpose, purpose)
	}
	k, err := hkdf.Key(sha256.New, d.master, d.salt, info(d.app, "v1", purpose, scope), n)
	if err != nil {
		return nil, fmt.Errorf("keyderive: %w", err)
	}
	return k, nil
}

func info(fields ...string) string {
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(strconv.Itoa(len(f)))
		b.WriteByte(':')
		b.WriteString(f)
	}
	return b.String()
}
