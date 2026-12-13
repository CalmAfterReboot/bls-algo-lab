// Package baoshamir implements shamir.Splitter with OpenBao's Shamir code,
// the implementation that splits the unseal key of an OpenBao (Vault fork)
// cluster.
//
// Verified against github.com/openbao/openbao/sdk/v2 v2.7.1 (tag sdk/v2.7.1)
// source: sdk/helper/shamir/shamir.go:192 Split(secret []byte, parts,
// threshold int) ([][]byte, error) — 2 <= threshold <= parts <= 255; :251
// Combine(parts [][]byte) ([]byte, error). Randomness is crypto/rand
// (shamir.go:7, :38, :62); there is no injection point, which is fine for
// production but is why the in-repo GF256 type takes an io.Reader for tests.
//
// The module declares go 1.27.0, so this sub-module needs Go 1.27.
//
// Operational notes: give each share to a different person over a different
// channel, never store threshold-many shares together, and remember that
// Combine cannot tell a wrong share from a right one. It returns garbage, so
// verify the result (for example by decrypting a known value) before acting
// on it.
package baoshamir

import "github.com/openbao/openbao/sdk/v2/helper/shamir"

// Splitter wraps OpenBao's package-level functions.
type Splitter struct{}

// Split implements shamir.Splitter.
func (Splitter) Split(secret []byte, parts, threshold int) ([][]byte, error) {
	return shamir.Split(secret, parts, threshold)
}

// Combine implements shamir.Splitter.
func (Splitter) Combine(shares [][]byte) ([]byte, error) { return shamir.Combine(shares) }
