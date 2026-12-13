// Package godigest uses github.com/opencontainers/go-digest, the OCI
// reference implementation, for digest parsing and verification.
//
// Verified against go-digest v1.0.0 source: digest.go:87
// FromReader(rd io.Reader) (Digest, error), :81 Parse(s string) (Digest, error),
// :103 (Digest).Validate() error, :127 (Digest).Verifier() Verifier.
package godigest

import (
	"io"

	"github.com/opencontainers/go-digest"
)

// Compute returns the canonical digest of r.
func Compute(r io.Reader) (string, error) {
	d, err := digest.FromReader(r)
	return d.String(), err
}

// Verify streams r through a verifier for want.
func Verify(r io.Reader, want string) (bool, error) {
	d, err := digest.Parse(want)
	if err != nil {
		return false, err
	}
	v := d.Verifier()
	if _, err := io.Copy(v, r); err != nil {
		return false, err
	}
	return v.Verified(), nil
}
