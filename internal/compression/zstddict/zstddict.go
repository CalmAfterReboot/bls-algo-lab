// Package zstddict compresses small, repetitive records (JSON events, syslog
// lines) with a shared, versioned dictionary.
//
// A 300-byte audit event has too little history for LZ77 to find matches,
// and generic compressors may even make it bigger (header overhead). Priming
// the compressor with a dictionary of typical content ("{"user":"…",
// "action":"…", field names, common values) lets even the first bytes of a
// record match. Every frame starts with a uvarint dictionary ID, so
// dictionaries can be rotated: old records stay readable while new ones use
// the new dictionary. Stdlib DEFLATE supports preset dictionaries
// (flate.NewWriterDict), which is the stand-in here; adapters/klauspostdict
// uses Zstandard dictionaries and zstd.BuildDict to train them from samples.
package zstddict

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"io"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrUnknownDict means a frame names a dictionary not in the registry.
	ErrUnknownDict = Error("zstddict: unknown dictionary id")
	// ErrTooLarge rejects oversized output.
	ErrTooLarge = Error("zstddict: decoded record exceeds limit")
)

// Codec compresses one record with a given dictionary.
type Codec interface {
	Encode(dict, src []byte) ([]byte, error)
	Decode(dict, src []byte, maxLen int) ([]byte, error)
}

// Registry holds dictionaries by ID; the highest-registered "current" one encodes.
type Registry struct {
	mu      sync.RWMutex
	codec   Codec
	dicts   map[uint64][]byte
	current uint64
	maxLen  int
}

// NewRegistry returns an empty registry.
func NewRegistry(c Codec, maxLen int) *Registry {
	return &Registry{codec: c, dicts: map[uint64][]byte{}, maxLen: maxLen}
}

// Add registers dict under id and makes it current.
func (r *Registry) Add(id uint64, dict []byte) {
	r.mu.Lock()
	r.dicts[id], r.current = append([]byte(nil), dict...), id
	r.mu.Unlock()
}

// Encode compresses src with the current dictionary.
func (r *Registry) Encode(src []byte) ([]byte, error) {
	r.mu.RLock()
	id, dict := r.current, r.dicts[r.current]
	r.mu.RUnlock()
	body, err := r.codec.Encode(dict, src)
	if err != nil {
		return nil, err
	}
	return append(binary.AppendUvarint(nil, id), body...), nil
}

// Decode reads the dictionary ID and decompresses.
func (r *Registry) Decode(frame []byte) ([]byte, error) {
	id, n := binary.Uvarint(frame)
	if n <= 0 {
		return nil, fmt.Errorf("%w: bad header", ErrUnknownDict)
	}
	r.mu.RLock()
	dict, ok := r.dicts[id]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %d", ErrUnknownDict, id)
	}
	return r.codec.Decode(dict, frame[n:], r.maxLen)
}

// Deflate is a stdlib Codec with preset dictionaries.
type Deflate struct{}

// Encode implements Codec.
func (Deflate) Encode(dict, src []byte) ([]byte, error) {
	var b bytes.Buffer
	w, err := flate.NewWriterDict(&b, flate.BestCompression, dict)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(src); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Decode implements Codec.
func (Deflate) Decode(dict, src []byte, maxLen int) ([]byte, error) {
	rd := flate.NewReaderDict(bytes.NewReader(src), dict)
	defer rd.Close()
	out, err := io.ReadAll(io.LimitReader(rd, int64(maxLen)+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxLen {
		return nil, ErrTooLarge
	}
	return out, nil
}
