// Package jsonstream decodes huge JSON exports record by record instead of
// reading them whole: NDJSON (one value per line) or a top-level array.
//
// io.ReadAll + json.Unmarshal on a multi-gigabyte sign-in log or an untrusted
// request body allocates the entire payload (and then some) and can OOM-kill
// the process. json.Decoder reads tokens from an io.Reader, so memory is
// bounded by the largest single record. Two more caps make it safe for
// untrusted input: a byte limit that fails loudly (io.LimitReader silently
// truncates, which looks like a clean EOF), and a record limit. For HTTP,
// wrap the body with http.MaxBytesReader, which also tells the server to
// close the connection. From Go 1.27, encoding/json is backed by the v2
// implementation, which rejects invalid UTF-8 and duplicate object names.
package jsonstream

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrTooLarge means the input exceeded MaxBytes.
	ErrTooLarge = Error("jsonstream: input exceeds byte limit")
	// ErrTooMany means the input exceeded MaxRecords.
	ErrTooMany = Error("jsonstream: too many records")
)

// Limits bound the decode.
type Limits struct {
	MaxBytes      int64
	MaxRecords    int
	DisallowExtra bool // reject unknown fields
}

type strictLimit struct {
	r io.Reader
	n int64
}

func (s *strictLimit) Read(p []byte) (int, error) {
	if s.n <= 0 {
		var one [1]byte
		if n, _ := s.r.Read(one[:]); n > 0 {
			return 0, ErrTooLarge
		}
		return 0, io.EOF
	}
	if int64(len(p)) > s.n {
		p = p[:s.n]
	}
	n, err := s.r.Read(p)
	s.n -= int64(n)
	return n, err
}

// Decode calls fn for every record in r and returns the count.
func Decode[T any](ctx context.Context, r io.Reader, lim Limits, fn func(T) error) (int, error) {
	br := bufio.NewReader(&strictLimit{r: r, n: lim.MaxBytes})
	array := false
	for {
		b, err := br.Peek(1)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, nil
			}
			return 0, err
		}
		if b[0] == ' ' || b[0] == '\n' || b[0] == '\r' || b[0] == '\t' {
			_, _ = br.ReadByte()
			continue
		}
		array = b[0] == '['
		break
	}
	dec := json.NewDecoder(br)
	if lim.DisallowExtra {
		dec.DisallowUnknownFields()
	}
	if array {
		if _, err := dec.Token(); err != nil {
			return 0, fmt.Errorf("jsonstream: %w", err)
		}
	}
	n := 0
	for {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if array && !dec.More() {
			_, err := dec.Token() // closing ]
			return n, wrap(err)
		}
		var v T
		if err := dec.Decode(&v); err != nil {
			if !array && errors.Is(err, io.EOF) {
				return n, nil
			}
			return n, wrap(err)
		}
		if n++; lim.MaxRecords > 0 && n > lim.MaxRecords {
			return n - 1, ErrTooMany
		}
		if err := fn(v); err != nil {
			return n, err
		}
	}
}

func wrap(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrTooLarge) {
		return ErrTooLarge
	}
	return fmt.Errorf("jsonstream: %w", err)
}
