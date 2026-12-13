// Package erasure protects data against lost shards with erasure codes.
//
// Data is split into k data shards plus m parity shards; any k of the k+m
// shards rebuild the original. Reed-Solomon codes achieve this for any m by
// treating shard bytes as polynomial values over GF(2^8) (MinIO, Ceph, Backblaze,
// HDFS). Compared with 3x replication, a 10+4 layout survives 4 lost disks
// for 1.4x storage instead of 3x. The cost is CPU for encoding and
// reconstruction, and reads that must gather k shards.
//
// XORParity is the in-repo teaching version: m = 1 (RAID-5 style), where the
// parity shard is the XOR of the data shards and any one lost shard is the XOR
// of the others. adapters/reedsolomon supplies github.com/klauspost/reedsolomon
// for m > 1 behind the same Coder port.
package erasure

import (
	"fmt"
	"io"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrTooFewShards means more shards are missing than parity can repair.
	ErrTooFewShards = Error("erasure: too many shards missing")
	// ErrShardSize reports inconsistent shard sizes.
	ErrShardSize = Error("erasure: shards differ in size")
)

// Coder is the subset of klauspost/reedsolomon's Encoder this repository uses.
type Coder interface {
	Split(data []byte) ([][]byte, error)
	Encode(shards [][]byte) error
	Reconstruct(shards [][]byte) error
	Join(dst io.Writer, shards [][]byte, outSize int) error
}

// XORParity is k data shards + 1 parity shard.
type XORParity struct{ k int }

// NewXORParity returns a coder for k data shards (k >= 2).
func NewXORParity(k int) (*XORParity, error) {
	if k < 2 {
		return nil, fmt.Errorf("erasure: need at least 2 data shards")
	}
	return &XORParity{k: k}, nil
}

// Split pads data and returns k+1 equal shards (parity empty until Encode).
func (x *XORParity) Split(data []byte) ([][]byte, error) {
	size := (len(data) + x.k - 1) / x.k
	shards := make([][]byte, x.k+1)
	for i := range x.k {
		shards[i] = make([]byte, size)
		if start := i * size; start < len(data) {
			copy(shards[i], data[start:min(start+size, len(data))])
		}
	}
	shards[x.k] = make([]byte, size)
	return shards, nil
}

// Encode fills the parity shard.
func (x *XORParity) Encode(shards [][]byte) error {
	p := shards[x.k]
	clear(p)
	for _, s := range shards[:x.k] {
		if len(s) != len(p) {
			return ErrShardSize
		}
		for i := range p {
			p[i] ^= s[i]
		}
	}
	return nil
}

// Reconstruct rebuilds at most one nil shard in place.
func (x *XORParity) Reconstruct(shards [][]byte) error {
	missing, size := -1, 0
	for i, s := range shards {
		if s == nil {
			if missing >= 0 {
				return ErrTooFewShards
			}
			missing = i
			continue
		}
		size = len(s)
	}
	if missing < 0 {
		return nil
	}
	rebuilt := make([]byte, size)
	for i, s := range shards {
		if i == missing {
			continue
		}
		if len(s) != size {
			return ErrShardSize
		}
		for j := range rebuilt {
			rebuilt[j] ^= s[j]
		}
	}
	shards[missing] = rebuilt
	return nil
}

// Join writes the first outSize bytes of the data shards to dst.
func (x *XORParity) Join(dst io.Writer, shards [][]byte, outSize int) error {
	for _, s := range shards[:x.k] {
		if outSize <= 0 {
			break
		}
		n := min(len(s), outSize)
		if _, err := dst.Write(s[:n]); err != nil {
			return err
		}
		outSize -= n
	}
	return nil
}
