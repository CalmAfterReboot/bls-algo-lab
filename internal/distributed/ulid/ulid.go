// Package ulid generates ULIDs: 128-bit IDs made of a 48-bit millisecond
// timestamp and 80 random bits, written as 26 Crockford base32 characters.
// They sort by creation time as strings and as bytes, with no coordination.
//
// Time-ordered keys append to the right edge of a B+ tree index instead of
// splitting random pages, which is why they beat UUIDv4 primary keys. Within
// one millisecond this generator is monotonic: it increments the previous
// random part instead of drawing a new one (and fails rather than wrap).
// If the wall clock steps back it keeps the last timestamp, so IDs never go
// backwards. The trade-off: IDs leak creation time and rough volume.
// Go 1.27 also adds a standard-library uuid package with NewV7 (RFC 9562).
// adapters/oklog wraps github.com/oklog/ulid/v2.
package ulid

import (
	"fmt"
	"io"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrOverflow means more IDs were requested in one millisecond than the
	// random part can count.
	ErrOverflow = Error("ulid: monotonic entropy overflow")
	// ErrFormat reports an invalid string.
	ErrFormat = Error("ulid: invalid encoding")
)

const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ID is a ULID.
type ID [16]byte

// Time returns the embedded timestamp.
func (id ID) Time() time.Time {
	ms := uint64(id[0])<<40 | uint64(id[1])<<32 | uint64(id[2])<<24 | uint64(id[3])<<16 | uint64(id[4])<<8 | uint64(id[5])
	return time.UnixMilli(int64(ms)).UTC()
}

func get5(hi, lo uint64, low int) byte {
	switch {
	case low >= 64:
		return byte(hi>>(low-64)) & 31
	case low == 0:
		return byte(lo) & 31
	default:
		return byte((lo>>low)|(hi<<(64-low))) & 31
	}
}

// String returns the 26-character Crockford base32 form.
func (id ID) String() string {
	var hi, lo uint64
	for i := range 8 {
		hi = hi<<8 | uint64(id[i])
		lo = lo<<8 | uint64(id[8+i])
	}
	var b [26]byte
	for i := range b {
		b[i] = alphabet[get5(hi, lo, 125-5*i)]
	}
	return string(b[:])
}

// Parse decodes a ULID string (case-insensitive).
func Parse(s string) (ID, error) {
	var id ID
	if len(s) != 26 {
		return id, ErrFormat
	}
	var hi, lo uint64
	for i := range 26 {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		v := -1
		for j := range len(alphabet) {
			if alphabet[j] == c {
				v = j
				break
			}
		}
		if v < 0 || (i == 0 && v > 7) {
			return id, ErrFormat
		}
		hi = hi<<5 | lo>>59
		lo = lo<<5 | uint64(v)
	}
	for i := range 8 {
		id[i] = byte(hi >> (56 - 8*i))
		id[8+i] = byte(lo >> (56 - 8*i))
	}
	return id, nil
}

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Generator produces monotonic ULIDs. Safe for concurrent use.
type Generator struct {
	mu      sync.Mutex
	clock   Clock
	entropy io.Reader
	lastMs  uint64
	last    ID
}

// NewGenerator wires a clock and entropy (crypto/rand.Reader in production).
func NewGenerator(c Clock, entropy io.Reader) *Generator {
	return &Generator{clock: c, entropy: entropy}
}

// New returns the next ID.
func (g *Generator) New() (ID, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ms := uint64(g.clock.Now().UnixMilli())
	if ms <= g.lastMs && g.lastMs != 0 {
		id := g.last
		for i := 15; i >= 6; i-- { // increment the 80-bit random part
			id[i]++
			if id[i] != 0 {
				g.last = id
				return id, nil
			}
		}
		return ID{}, ErrOverflow
	}
	var id ID
	for i := range 6 {
		id[i] = byte(ms >> (40 - 8*i))
	}
	if _, err := io.ReadFull(g.entropy, id[6:]); err != nil {
		return ID{}, fmt.Errorf("ulid: entropy: %w", err)
	}
	g.lastMs, g.last = ms, id
	return id, nil
}
