// Package reedsolomon supplies Reed-Solomon erasure coding from
// github.com/klauspost/reedsolomon as an erasure.Coder.
//
// Verified against klauspost/reedsolomon v1.14.2 source: reedsolomon.go:452
// New(dataShards, parityShards int, opts ...Option) (Encoder, error); the
// Encoder interface declares Encode(shards [][]byte) error (line 33),
// Verify (44), Reconstruct(shards [][]byte) error (61),
// Split(data []byte) ([][]byte, error) (124) and
// Join(dst io.Writer, shards [][]byte, outSize int) error (132), so the
// library's Encoder satisfies erasure.Coder directly.
package reedsolomon

import (
	"github.com/klauspost/reedsolomon"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/erasure"
)

// New returns a k+m Reed-Solomon coder (any m shards may be lost).
func New(data, parity int) (erasure.Coder, error) { return reedsolomon.New(data, parity) }
