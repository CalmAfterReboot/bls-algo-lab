// Package klauspostdict implements zstddict.Codec with Zstandard dictionaries
// from github.com/klauspost/compress/zstd.
//
// Verified against klauspost/compress v1.20.5 source: encoder_options.go:389
// WithEncoderDict(dict []byte) EOption, decoder_options.go:112
// WithDecoderDicts(dicts ...[]byte) DOption, encoder.go:730
// EncodeAll(src, dst []byte) []byte, decoder.go:359 DecodeAll(input, dst []byte) ([]byte, error),
// dict.go:191 BuildDict(o BuildDictOptions) ([]byte, error) with fields ID,
// Contents, History, Offsets, CompatV155, Level, DebugOut. These options
// expect a dictionary in zstd format (for example one made by BuildDict).
// Encoders and decoders are created per call for clarity; pool them in hot paths.
package klauspostdict

import (
	"github.com/klauspost/compress/zstd"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/zstddict"
)

// Codec implements zstddict.Codec.
type Codec struct{}

// Encode implements zstddict.Codec.
func (Codec) Encode(dict, src []byte) ([]byte, error) {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderDict(dict))
	if err != nil {
		return nil, err
	}
	defer enc.Close()
	return enc.EncodeAll(src, nil), nil
}

// Decode implements zstddict.Codec.
func (Codec) Decode(dict, src []byte, maxLen int) ([]byte, error) {
	dec, err := zstd.NewReader(nil, zstd.WithDecoderDicts(dict), zstd.WithDecoderMaxMemory(uint64(maxLen)))
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	out, err := dec.DecodeAll(src, nil)
	if err != nil {
		return nil, err
	}
	if len(out) > maxLen {
		return nil, zstddict.ErrTooLarge
	}
	return out, nil
}

// Train builds a dictionary from sample records.
func Train(id uint32, samples [][]byte, history []byte) ([]byte, error) {
	return zstd.BuildDict(zstd.BuildDictOptions{ID: id, Contents: samples, History: history, Offsets: [3]int{1, 4, 8}})
}
