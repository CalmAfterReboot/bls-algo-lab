// Package totp implements TOTP (RFC 6238) on top of HOTP (RFC 4226) with the
// replay protection the RFC requires.
//
// HOTP computes HMAC(secret, 8-byte big-endian counter), takes 4 bytes at the
// offset given by the last nibble ("dynamic truncation") and reduces them
// modulo 10^digits. TOTP uses counter = floor(unix / period). Validation
// accepts ±Skew steps for clock drift; RFC 6238 §5.2 also says a verified OTP
// must not be accepted again, so Validator records the last accepted counter
// per account in a ReplayStore and rejects anything not newer.
package totp

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"hash"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports invalid configuration.
	ErrConfig = Error("totp: invalid config")
	// ErrReplay is returned when a code (or an older one) was already used.
	ErrReplay = Error("totp: code already used")
)

// Clock is the time source.
type Clock interface{ Now() time.Time }

// ReplayStore remembers the highest accepted counter per account.
// Accept must be atomic: return false if counter <= the stored value.
type ReplayStore interface {
	Accept(ctx context.Context, account string, counter uint64) (bool, error)
}

// MemoryReplayStore is a single-process ReplayStore. Use Redis/SQL with an
// atomic compare-and-set when several replicas validate codes.
type MemoryReplayStore struct {
	mu   sync.Mutex
	last map[string]uint64
}

// NewMemoryReplayStore returns an empty store.
func NewMemoryReplayStore() *MemoryReplayStore {
	return &MemoryReplayStore{last: make(map[string]uint64)}
}

// Accept implements ReplayStore.
func (m *MemoryReplayStore) Accept(_ context.Context, account string, counter uint64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if last, ok := m.last[account]; ok && counter <= last {
		return false, nil
	}
	m.last[account] = counter
	return true, nil
}

// HOTP returns the RFC 4226 code for counter.
func HOTP(newHash func() hash.Hash, secret []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(newHash, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, bin%mod)
}

// Config tunes validation. Zero values pick RFC defaults (30 s, 6 digits,
// HMAC-SHA1, skew 1).
type Config struct {
	Period  time.Duration
	Digits  int
	Skew    uint
	NewHash func() hash.Hash
}

// Validator checks codes with drift tolerance and replay protection.
type Validator struct {
	cfg   Config
	clock Clock
	store ReplayStore
}

// NewValidator wires the clock and replay store.
func NewValidator(cfg Config, c Clock, s ReplayStore) (*Validator, error) {
	if c == nil || s == nil || cfg.Skew > 2 {
		return nil, ErrConfig
	}
	if cfg.Period == 0 {
		cfg.Period = 30 * time.Second
	}
	if cfg.Digits == 0 {
		cfg.Digits = 6
	}
	if cfg.NewHash == nil {
		cfg.NewHash = sha1.New
	}
	if cfg.Digits < 6 || cfg.Digits > 8 || cfg.Period < time.Second {
		return nil, ErrConfig
	}
	return &Validator{cfg: cfg, clock: c, store: s}, nil
}

// Code returns the current code (for enrolment checks and tests).
func (v *Validator) Code(secret []byte) string {
	return HOTP(v.cfg.NewHash, secret, v.counter(v.clock.Now()), v.cfg.Digits)
}

// Validate checks code for account. It returns ErrReplay for reuse.
func (v *Validator) Validate(ctx context.Context, account string, secret []byte, code string) (bool, error) {
	now := v.counter(v.clock.Now())
	for d := -int64(v.cfg.Skew); d <= int64(v.cfg.Skew); d++ {
		c := uint64(int64(now) + d)
		want := HOTP(v.cfg.NewHash, secret, c, v.cfg.Digits)
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			fresh, err := v.store.Accept(ctx, account, c)
			if err != nil {
				return false, fmt.Errorf("totp: replay store: %w", err)
			}
			if !fresh {
				return false, ErrReplay
			}
			return true, nil
		}
	}
	return false, nil
}

func (v *Validator) counter(t time.Time) uint64 {
	return uint64(t.Unix()) / uint64(v.cfg.Period/time.Second)
}
