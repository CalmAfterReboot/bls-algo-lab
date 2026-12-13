// Package xxhash provides xxHash64 from github.com/cespare/xxhash/v2 as a
// checksum.Hasher64.
//
// Verified against cespare/xxhash v2.3.0 source: xxhash_other.go:7
// Sum64(b []byte) uint64 (with an assembly fast path on amd64/arm64),
// xxhash_unsafe.go:38 Sum64String(s string) uint64.
package xxhash

import "github.com/cespare/xxhash/v2"

// Hasher implements checksum.Hasher64.
type Hasher struct{}

// Sum64 implements checksum.Hasher64.
func (Hasher) Sum64(b []byte) uint64 { return xxhash.Sum64(b) }
