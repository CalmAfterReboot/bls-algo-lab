// Package klauspostzstd supplies Zstandard decoders and encoders from
// github.com/klauspost/compress/zstd with explicit memory limits.
//
// Verified against klauspost/compress v1.20.5 source: zstd/decoder.go:90
// NewReader(r io.Reader, opts ...DOption) (*Decoder, error), :660
// IOReadCloser() io.ReadCloser; decoder_options.go:90
// WithDecoderMaxMemory(n uint64) DOption (lines 88-89: "Maximum is 1 << 63
// bytes. Default is 64GiB."), :150 WithDecoderMaxWindow(size uint64);
// encoder.go:71 NewWriter(w io.Writer, opts ...EOption) (*Encoder, error),
// encoder_options.go:236 WithEncoderLevel. Pin v1.20.2 or later
// (GO-2026-6865); v1.18.7 or later is also needed for s2 (GO-2026-5841).
package klauspostzstd

import (
	"io"

	"github.com/klauspost/compress/zstd"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/zstdsafe"
)

// Factory returns a zstdsafe.DecoderFactory with bounded decoder memory.
func Factory(maxMemory, maxWindow uint64) zstdsafe.DecoderFactory {
	return func(r io.Reader) (io.ReadCloser, error) {
		d, err := zstd.NewReader(r, zstd.WithDecoderMaxMemory(maxMemory), zstd.WithDecoderMaxWindow(maxWindow))
		if err != nil {
			return nil, err
		}
		return d.IOReadCloser(), nil
	}
}

// NewWriter returns a streaming encoder at the default level.
func NewWriter(w io.Writer) (io.WriteCloser, error) {
	return zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.SpeedDefault))
}
