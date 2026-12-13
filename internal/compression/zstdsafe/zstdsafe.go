// Package zstdsafe decompresses untrusted streams without letting a
// decompression bomb exhaust memory or disk.
//
// Zstandard (RFC 8878) combines LZ77 matching with finite-state entropy
// coding and decompresses at several hundred MB/s, which also makes it a good
// bomb: a few kilobytes can expand to gigabytes. klauspost/compress/zstd's
// own default memory cap is 64 GiB (WithDecoderMaxMemory docs), so callers
// must bound output themselves. Decompressor enforces an output cap and an
// expansion-ratio cap while streaming, and checks ctx between chunks. The
// codec is a dependency: tests use stdlib gzip; adapters/klauspostzstd
// supplies zstd with window and memory limits. Keep klauspost/compress at
// v1.20.2 or later (GO-2026-6865, a panic on crafted frames).
package zstdsafe

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrTooLarge means output exceeded MaxOutput.
	ErrTooLarge = Error("zstdsafe: decompressed size exceeds limit")
	// ErrRatio means output/input exceeded MaxRatio.
	ErrRatio = Error("zstdsafe: expansion ratio exceeds limit")
)

// DecoderFactory wraps a compressed reader (gzip.NewReader, zstd, ...).
type DecoderFactory func(r io.Reader) (io.ReadCloser, error)

// Limits bound decompression.
type Limits struct {
	MaxOutput int64
	MaxRatio  int64 // 0 disables the ratio check
}

type counting struct {
	r io.Reader
	n int64
}

func (c *counting) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Decompressor applies limits around any codec.
type Decompressor struct {
	newDec DecoderFactory
	lim    Limits
}

// New wires a codec and limits.
func New(f DecoderFactory, lim Limits) *Decompressor { return &Decompressor{newDec: f, lim: lim} }

// Decompress streams src into dst and returns bytes written.
func (d *Decompressor) Decompress(ctx context.Context, src io.Reader, dst io.Writer) (int64, error) {
	in := &counting{r: src}
	dec, err := d.newDec(in)
	if err != nil {
		return 0, fmt.Errorf("zstdsafe: %w", err)
	}
	defer dec.Close()
	buf := make([]byte, 32<<10)
	var out int64
	for {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		n, rerr := dec.Read(buf)
		if n > 0 {
			out += int64(n)
			if out > d.lim.MaxOutput {
				return out, ErrTooLarge
			}
			if d.lim.MaxRatio > 0 && in.n > 0 && out > d.lim.MaxRatio*in.n && out > 1<<20 {
				return out, ErrRatio
			}
			if _, err := dst.Write(buf[:n]); err != nil {
				return out, err
			}
		}
		if errors.Is(rerr, io.EOF) {
			return out, nil
		}
		if rerr != nil {
			return out, fmt.Errorf("zstdsafe: %w", rerr)
		}
	}
}
