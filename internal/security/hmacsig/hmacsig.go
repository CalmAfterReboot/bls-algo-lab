// Package hmacsig verifies signed webhooks with HMAC-SHA256 (RFC 2104).
//
// HMAC(K, m) = H((K ^ opad) || H((K ^ ipad) || m)). The nested construction
// is what defeats length extension: SHA256(secret || message) lets an attacker
// append data and compute a valid tag without the secret.
//
// Header format (Stripe-style): "t=<unix>,v1=<hex>" where the MAC covers
// "<t>.<body>". The timestamp bounds the replay window, a bounded replay cache
// rejects exact repeats inside it, comparison is constant-time (hmac.Equal),
// and the body is read through http.MaxBytesReader.
package hmacsig

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrConfig reports invalid configuration.
	ErrConfig = Error("hmacsig: invalid config")
	// ErrHeader reports a missing or malformed signature header.
	ErrHeader = Error("hmacsig: malformed signature header")
	// ErrStale reports a timestamp outside the tolerance.
	ErrStale = Error("hmacsig: timestamp outside tolerance")
	// ErrSignature reports a MAC mismatch.
	ErrSignature = Error("hmacsig: signature mismatch")
	// ErrReplay reports a repeated delivery.
	ErrReplay = Error("hmacsig: replayed delivery")
)

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Sign returns the header value for body at t (used by senders and tests).
func Sign(secret, body []byte, t time.Time) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac(secret, ts, body))
}

func mac(secret []byte, ts string, body []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(ts))
	m.Write([]byte{'.'})
	m.Write(body)
	return m.Sum(nil)
}

// Config tunes verification.
type Config struct {
	Secret     []byte
	Tolerance  time.Duration // typically 5 minutes
	MaxReplays int           // replay-cache capacity
	MaxBody    int64
}

// Verifier checks signatures. Safe for concurrent use.
type Verifier struct {
	cfg   Config
	clock Clock
	mu    sync.Mutex
	seen  map[string]time.Time
}

// NewVerifier validates cfg (secret of at least 32 bytes).
func NewVerifier(cfg Config, c Clock) (*Verifier, error) {
	if len(cfg.Secret) < 32 || cfg.Tolerance <= 0 || cfg.MaxReplays < 1 || cfg.MaxBody < 1 || c == nil {
		return nil, ErrConfig
	}
	return &Verifier{cfg: cfg, clock: c, seen: make(map[string]time.Time)}, nil
}

// Verify checks header against body.
func (v *Verifier) Verify(header string, body []byte) error {
	var ts, sig string
	for _, part := range strings.Split(header, ",") {
		k, val, _ := strings.Cut(part, "=")
		switch k {
		case "t":
			ts = val
		case "v1":
			sig = val
		}
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	got, herr := hex.DecodeString(sig)
	if err != nil || herr != nil || len(got) != sha256.Size {
		return ErrHeader
	}
	now := v.clock.Now()
	if d := now.Sub(time.Unix(sec, 0)); d > v.cfg.Tolerance || d < -v.cfg.Tolerance {
		return ErrStale
	}
	if !hmac.Equal(got, mac(v.cfg.Secret, ts, body)) {
		return ErrSignature
	}
	return v.remember(sig, now)
}

func (v *Verifier) remember(sig string, now time.Time) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, dup := v.seen[sig]; dup {
		return ErrReplay
	}
	if len(v.seen) >= v.cfg.MaxReplays {
		for k, at := range v.seen {
			if now.Sub(at) > v.cfg.Tolerance { // older than the window: harmless to forget
				delete(v.seen, k)
			}
		}
		if len(v.seen) >= v.cfg.MaxReplays {
			return ErrReplay // fail closed under flood
		}
	}
	v.seen[sig] = now
	return nil
}

// Middleware verifies the header named header and passes the verified body on.
func (v *Verifier) Middleware(next http.Handler, header string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, v.cfg.MaxBody))
		if err != nil {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		if err := v.Verify(r.Header.Get(header), body); err != nil {
			http.Error(w, fmt.Sprintf("rejected: %v", err), http.StatusUnauthorized)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}
