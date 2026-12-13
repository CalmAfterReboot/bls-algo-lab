// Package shamir splits a secret into n shares so that any k reconstruct it
// and k-1 reveal nothing (Shamir, 1979).
//
// For every secret byte, pick a random polynomial of degree k-1 over GF(256)
// whose constant term is that byte, and give share i the value at x=i.
// Combine uses Lagrange interpolation at x=0. Each share is one byte longer
// than the secret: the last byte is its x coordinate (the same layout as
// HashiCorp Vault and OpenBao).
//
// This in-repo version is a reference that uses branch-free GF(256)
// arithmetic (no lookup tables, so no cache-timing leaks and no package
// globals). For production prefer the OpenBao adapter in heavy/openbao.
// Splitting achieves nothing if all shares end up in one vault or backup.
package shamir

import (
	"fmt"
	"io"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrParams reports invalid parts/threshold or an empty secret.
	ErrParams = Error("shamir: need 2 <= threshold <= parts <= 255 and a non-empty secret")
	// ErrShares reports too few, inconsistent or duplicate shares.
	ErrShares = Error("shamir: invalid shares")
)

// Splitter is the port key-ceremony code depends on.
type Splitter interface {
	Split(secret []byte, parts, threshold int) ([][]byte, error)
	Combine(shares [][]byte) ([]byte, error)
}

// GF256 implements Splitter with an injected randomness source
// (crypto/rand.Reader in production).
type GF256 struct{ rnd io.Reader }

// New returns a GF256 splitter.
func New(rnd io.Reader) *GF256 { return &GF256{rnd: rnd} }

// mul multiplies in GF(2^8) modulo x^8+x^4+x^3+x+1 without branches.
func mul(a, b byte) byte {
	var p byte
	for range 8 {
		p ^= a & -(b & 1)
		a = (a << 1) ^ (0x1b & -(a >> 7))
		b >>= 1
	}
	return p
}

// inv returns a^254 = a^-1 (inv(0) = 0, never used).
func inv(a byte) byte {
	r := byte(1)
	for range 254 {
		r = mul(r, a)
	}
	return r
}

// Split implements Splitter.
func (g *GF256) Split(secret []byte, parts, threshold int) ([][]byte, error) {
	if len(secret) == 0 || threshold < 2 || parts < threshold || parts > 255 {
		return nil, ErrParams
	}
	shares := make([][]byte, parts)
	for i := range shares {
		shares[i] = make([]byte, len(secret)+1)
		shares[i][len(secret)] = byte(i + 1)
	}
	coeffs := make([]byte, threshold-1)
	for idx, s := range secret {
		if _, err := io.ReadFull(g.rnd, coeffs); err != nil {
			return nil, fmt.Errorf("shamir: randomness: %w", err)
		}
		for i := range shares {
			x := byte(i + 1)
			y := byte(0)
			for j := len(coeffs) - 1; j >= 0; j-- { // Horner
				y = mul(y, x) ^ coeffs[j]
			}
			shares[i][idx] = mul(y, x) ^ s
		}
	}
	clear(coeffs)
	return shares, nil
}

// Combine implements Splitter.
func (g *GF256) Combine(shares [][]byte) ([]byte, error) {
	if len(shares) < 2 {
		return nil, ErrShares
	}
	n := len(shares[0])
	xs := make([]byte, len(shares))
	seen := map[byte]bool{}
	for i, s := range shares {
		if len(s) != n || n < 2 || s[n-1] == 0 || seen[s[n-1]] {
			return nil, ErrShares
		}
		xs[i] = s[n-1]
		seen[xs[i]] = true
	}
	out := make([]byte, n-1)
	for idx := range out {
		var acc byte
		for i := range shares {
			num, den := byte(1), byte(1)
			for j := range shares {
				if i != j {
					num = mul(num, xs[j])       // (0 - x_j) = x_j in GF(2^8)
					den = mul(den, xs[i]^xs[j]) // (x_i - x_j)
				}
			}
			acc ^= mul(shares[i][idx], mul(num, inv(den)))
		}
		out[idx] = acc
	}
	return out, nil
}
