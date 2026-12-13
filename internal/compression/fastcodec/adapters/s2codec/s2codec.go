// Package s2codec provides S2 (klauspost/compress/s2, a faster Snappy
// successor) and LZ4 (pierrec/lz4/v4) as fastcodec.Codec implementations.
//
// Verified against klauspost/compress v1.20.5 source: s2/encode.go:117
// EncodeBetter(dst, src []byte) []byte, s2/decode.go:29
// DecodedLen(src []byte) (int, error) and :58 Decode(dst, src []byte) ([]byte, error).
// DecodedLen reads the length header first, so oversized payloads are refused
// before any allocation. pierrec/lz4 v4.1.34: writer.go:21 NewWriter(w io.Writer) *Writer,
// reader.go:22 NewReader(r io.Reader) *Reader.
package s2codec

import (
	"bytes"
	"io"

	"github.com/klauspost/compress/s2"
	"github.com/pierrec/lz4/v4"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/fastcodec"
)

// S2 implements fastcodec.Codec.
type S2 struct{}

// Encode implements fastcodec.Codec.
func (S2) Encode(src []byte) ([]byte, error) { return s2.EncodeBetter(nil, src), nil }

// Decode implements fastcodec.Codec.
func (S2) Decode(src []byte, maxLen int) ([]byte, error) {
	n, err := s2.DecodedLen(src)
	if err != nil {
		return nil, err
	}
	if n > maxLen {
		return nil, fastcodec.ErrTooLarge
	}
	return s2.Decode(nil, src)
}

// LZ4 implements fastcodec.Codec with the LZ4 frame format.
type LZ4 struct{}

// Encode implements fastcodec.Codec.
func (LZ4) Encode(src []byte) ([]byte, error) {
	var b bytes.Buffer
	w := lz4.NewWriter(&b)
	if _, err := w.Write(src); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Decode implements fastcodec.Codec.
func (LZ4) Decode(src []byte, maxLen int) ([]byte, error) {
	out, err := io.ReadAll(io.LimitReader(lz4.NewReader(bytes.NewReader(src)), int64(maxLen)+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxLen {
		return nil, fastcodec.ErrTooLarge
	}
	return out, nil
}
