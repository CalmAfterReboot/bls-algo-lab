// Package tokens generates unguessable session tokens, API keys, reset links
// and OAuth 2.0 PKCE values from a CSPRNG.
//
// The entropy source is injected so tests can be deterministic; production
// passes crypto/rand.Reader (the OS CSPRNG). math/rand must never be used
// here: its output is predictable from a few observed values or the seed.
// From Go 1.24 crypto/rand.Read never returns an error (it crashes the
// program instead), and crypto/rand.Text returns a 26-character base32 token.
// An injected reader can still fail, so errors are propagated.
package tokens

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrTooShort rejects tokens below 128 bits of entropy.
const ErrTooShort = Error("tokens: need at least 16 random bytes")

// Generator produces tokens from an entropy source.
type Generator struct{ entropy io.Reader }

// New wraps entropy; nil means crypto/rand.Reader.
func New(entropy io.Reader) *Generator {
	if entropy == nil {
		entropy = rand.Reader
	}
	return &Generator{entropy: entropy}
}

// Token returns n random bytes as unpadded base64url.
func (g *Generator) Token(n int) (string, error) {
	if n < 16 {
		return "", ErrTooShort
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(g.entropy, b); err != nil {
		return "", fmt.Errorf("tokens: entropy: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// PKCE returns an RFC 7636 code_verifier and its S256 code_challenge.
func (g *Generator) PKCE() (verifier, challenge string, err error) {
	verifier, err = g.Token(32) // 43 characters, within RFC 7636's 43-128
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:]), nil
}
