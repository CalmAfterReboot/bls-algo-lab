// Package ctcompare verifies bearer tokens without timing side channels.
//
// A naive == or bytes.Equal returns at the first differing byte, so response
// time reveals how many leading bytes matched and lets an attacker recover a
// secret byte by byte. subtle.ConstantTimeCompare inspects every byte, but it
// returns immediately when lengths differ (see crypto/subtle docs), so tokens
// are hashed to fixed 32-byte SHA-256 digests first. Storing digests rather
// than raw tokens also limits damage if the configuration leaks.
package ctcompare

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports an empty token set.
const ErrConfig = Error("ctcompare: need at least one token")

// Verifier holds SHA-256 digests of valid tokens.
type Verifier struct{ digests [][32]byte }

// NewVerifier hashes the accepted tokens (load them from a secret store).
func NewVerifier(tokens ...string) (*Verifier, error) {
	if len(tokens) == 0 {
		return nil, ErrConfig
	}
	v := &Verifier{}
	for _, t := range tokens {
		if t == "" {
			return nil, ErrConfig
		}
		v.digests = append(v.digests, sha256.Sum256([]byte(t)))
	}
	return v, nil
}

// Valid reports whether presented matches any token. It compares against
// every stored digest, so timing does not reveal which (if any) matched.
func (v *Verifier) Valid(presented string) bool {
	d := sha256.Sum256([]byte(presented))
	match := 0
	for i := range v.digests {
		match |= subtle.ConstantTimeCompare(d[:], v.digests[i][:])
	}
	return match == 1
}

// Middleware enforces "Authorization: Bearer <token>".
func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !v.Valid(tok) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
			http.Error(w, "unauthorised", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
