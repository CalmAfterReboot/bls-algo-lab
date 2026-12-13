// Package andybalholm provides a Brotli brotliasset.Encoder using
// github.com/andybalholm/brotli (a pure-Go port of the reference encoder).
//
// Verified against andybalholm/brotli v1.3.0 source: writer.go:42
// NewWriterLevel(dst io.Writer, level int) *Writer; reader.go:30
// NewReader(src io.Reader) *Reader. Level 11 is for build-time
// pre-compression only; use 4-5 if you must compress dynamically.
package andybalholm

import (
	"io"

	"github.com/andybalholm/brotli"
)

// Brotli implements brotliasset.Encoder.
type Brotli struct{ Level int }

// Token implements brotliasset.Encoder.
func (Brotli) Token() string { return "br" }

// Encode implements brotliasset.Encoder.
func (b Brotli) Encode(dst io.Writer, src []byte) error {
	w := brotli.NewWriterLevel(dst, b.Level)
	if _, err := w.Write(src); err != nil {
		return err
	}
	return w.Close()
}

// Decode is a helper for tests and tooling.
func Decode(r io.Reader) io.Reader { return brotli.NewReader(r) }
