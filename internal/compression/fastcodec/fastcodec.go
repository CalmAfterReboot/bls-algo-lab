// Package fastcodec frames payloads with a fast byte-oriented codec (S2, LZ4,
// Snappy-class) and decides when compression is worth doing.
//
// These codecs only find repeated byte sequences (no entropy coding), so
// they run at GB/s and suit internal RPC, Kafka batches, WALs and caches,
// where CPU matters more than the last 10% of ratio. Running Gzip level 6 on
// a 10 Gbps internal path burns CPU the network never needed. Packer skips
// tiny payloads and high-entropy (already compressed or encrypted) ones, and
// caps decoded size. The one-byte header records whether a payload was
// compressed. Tests use stdlib flate at BestSpeed; adapters provide S2
// (klauspost/compress/s2) and LZ4 (pierrec/lz4/v4).
package fastcodec

import (
	"bytes"
	"compress/flate"
	"io"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/entropy"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrFormat reports a bad header.
	ErrFormat = Error("fastcodec: unknown frame header")
	// ErrTooLarge reports a decoded size above MaxDecoded.
	ErrTooLarge = Error("fastcodec: decoded payload exceeds limit")
)

// Codec is a block codec.
type Codec interface {
	Encode(src []byte) ([]byte, error)
	Decode(src []byte, maxLen int) ([]byte, error)
}

const (
	raw        = 0
	compressed = 1
)

// Policy decides when to compress.
type Policy struct {
	MinSize    int     // skip below this (default 512)
	MaxEntropy float64 // skip above this bits/byte (default 7.5)
	MaxDecoded int     // decode cap
}

// Packer frames payloads.
type Packer struct {
	c Codec
	p Policy
}

// New wires a codec and policy.
func New(c Codec, p Policy) *Packer {
	if p.MinSize == 0 {
		p.MinSize = 512
	}
	if p.MaxEntropy == 0 {
		p.MaxEntropy = 7.5
	}
	return &Packer{c: c, p: p}
}

// Pack returns header||payload, compressing only when it helps.
func (k *Packer) Pack(src []byte) ([]byte, error) {
	if len(src) >= k.p.MinSize && entropy.Shannon(src) < k.p.MaxEntropy {
		enc, err := k.c.Encode(src)
		if err != nil {
			return nil, err
		}
		if len(enc) < len(src) {
			return append([]byte{compressed}, enc...), nil
		}
	}
	return append([]byte{raw}, src...), nil
}

// Unpack reverses Pack.
func (k *Packer) Unpack(frame []byte) ([]byte, error) {
	if len(frame) == 0 {
		return nil, ErrFormat
	}
	switch frame[0] {
	case raw:
		if len(frame)-1 > k.p.MaxDecoded {
			return nil, ErrTooLarge
		}
		return append([]byte(nil), frame[1:]...), nil
	case compressed:
		return k.c.Decode(frame[1:], k.p.MaxDecoded)
	}
	return nil, ErrFormat
}

// Flate is a stdlib Codec at BestSpeed (stand-in for S2/LZ4 in tests).
type Flate struct{}

// Encode implements Codec.
func (Flate) Encode(src []byte) ([]byte, error) {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestSpeed)
	if _, err := w.Write(src); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Decode implements Codec with a size cap.
func (Flate) Decode(src []byte, maxLen int) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(src))
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, int64(maxLen)+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxLen {
		return nil, ErrTooLarge
	}
	return out, nil
}
