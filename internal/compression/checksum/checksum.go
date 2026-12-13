// Package checksum frames records with CRC-32C and provides a pluggable fast
// 64-bit hash, for integrity and bucketing, never for security.
//
// CRC-32C (Castagnoli polynomial, used by iSCSI, ext4, Btrfs, gRPC and
// LevelDB) detects all burst errors up to 32 bits and is hardware
// accelerated on modern CPUs; Go's hash/crc32 uses those instructions when
// available. xxHash64 is a non-cryptographic hash that runs at memory speed,
// used for sharding, deduplication keys and hash tables. Neither resists an
// attacker who chooses inputs: use SHA-256/HMAC (security/hmacsig) for that.
// The Castagnoli table is built in the constructor; adapters/xxhash wraps
// github.com/cespare/xxhash/v2.
package checksum

import (
	"encoding/binary"
	"hash/crc32"
	"hash/fnv"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrChecksum reports a corrupt frame.
const ErrChecksum = Error("checksum: CRC-32C mismatch")

// Framer appends and verifies a 4-byte CRC-32C trailer.
type Framer struct{ table *crc32.Table }

// NewFramer builds the Castagnoli table.
func NewFramer() *Framer { return &Framer{table: crc32.MakeTable(crc32.Castagnoli)} }

// Seal returns payload || crc32c(payload) (big-endian).
func (f *Framer) Seal(payload []byte) []byte {
	return binary.BigEndian.AppendUint32(append([]byte(nil), payload...), crc32.Checksum(payload, f.table))
}

// Open verifies and strips the trailer.
func (f *Framer) Open(frame []byte) ([]byte, error) {
	if len(frame) < 4 {
		return nil, ErrChecksum
	}
	body, tail := frame[:len(frame)-4], frame[len(frame)-4:]
	if crc32.Checksum(body, f.table) != binary.BigEndian.Uint32(tail) {
		return nil, ErrChecksum
	}
	return body, nil
}

// Hasher64 is the port for fast non-cryptographic hashing.
type Hasher64 interface{ Sum64(b []byte) uint64 }

// FNV64a is the stdlib Hasher64 (slower than xxHash, but dependency-free).
type FNV64a struct{}

// Sum64 implements Hasher64.
func (FNV64a) Sum64(b []byte) uint64 {
	h := fnv.New64a()
	h.Write(b)
	return h.Sum64()
}

// Shard picks a shard for key with any Hasher64.
func Shard(h Hasher64, key []byte, shards int) int { return int(h.Sum64(key) % uint64(shards)) }
