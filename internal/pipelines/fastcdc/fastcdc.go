// Package fastcdc splits byte streams into content-defined chunks (FastCDC,
// Xia et al., USENIX ATC 2016) for deduplicated backups and build caches.
//
// A rolling "gear" hash, fp = (fp << 1) + G[byte], is updated per byte; a
// chunk ends where the top bits of fp are zero. Because the boundary depends
// on content, inserting bytes near the start of a VM image only changes the
// chunks around the edit, and later boundaries re-synchronise. With
// fixed-size blocks, the same one-byte insertion shifts every boundary and
// deduplication drops to almost zero. FastCDC adds two tricks used here: it
// skips hashing the first MinSize bytes of each chunk (cut-point skipping),
// and it uses a stricter mask before AvgSize and a looser one after
// (normalised chunking), which pulls chunk sizes towards the average.
//
// The gear table is generated from a seed in the constructor rather than
// stored as a package-level table, and chunk sizes are bounded so memory is
// O(MaxSize).
package fastcdc

import (
	"context"
	"errors"
	"io"
	"math/bits"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports invalid sizes.
const ErrConfig = Error("fastcdc: need 64 <= min < avg < max and avg a power of two")

// Chunker is immutable and safe for concurrent use.
type Chunker struct {
	gear          [256]uint64
	min, avg, max int
	maskS, maskL  uint64
}

// New builds a chunker; seed fixes the gear table (keep it constant to keep
// chunk boundaries stable across runs).
func New(minSize, avgSize, maxSize int, seed uint64) (*Chunker, error) {
	if minSize < 64 || minSize >= avgSize || avgSize >= maxSize || avgSize&(avgSize-1) != 0 {
		return nil, ErrConfig
	}
	c := &Chunker{min: minSize, avg: avgSize, max: maxSize}
	x := seed
	for i := range c.gear { // splitmix64
		x += 0x9e3779b97f4a7c15
		z := x
		z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
		z = (z ^ z>>27) * 0x94d049bb133111eb
		c.gear[i] = z ^ z>>31
	}
	b := bits.TrailingZeros(uint(avgSize))
	c.maskS = ^uint64(0) << (64 - (b + 1)) // harder: before avg
	c.maskL = ^uint64(0) << (64 - (b - 1)) // easier: after avg
	return c, nil
}

// cut returns the length of the first chunk in data.
func (c *Chunker) cut(data []byte) int {
	n := len(data)
	if n <= c.min {
		return n
	}
	n = min(n, c.max)
	normal := min(c.avg, n)
	var fp uint64
	i := c.min
	for ; i < normal; i++ {
		fp = fp<<1 + c.gear[data[i]]
		if fp&c.maskS == 0 {
			return i + 1
		}
	}
	for ; i < n; i++ {
		fp = fp<<1 + c.gear[data[i]]
		if fp&c.maskL == 0 {
			return i + 1
		}
	}
	return n
}

// Split reads r and calls fn for each chunk. fn must not retain the slice.
func (c *Chunker) Split(ctx context.Context, r io.Reader, fn func(chunk []byte) error) error {
	buf := make([]byte, 0, 2*c.max)
	eof := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		for !eof && len(buf) < c.max {
			n, err := r.Read(buf[len(buf):cap(buf)])
			buf = buf[:len(buf)+n]
			if errors.Is(err, io.EOF) {
				eof = true
			} else if err != nil {
				return err
			}
		}
		if len(buf) == 0 {
			return nil
		}
		k := c.cut(buf)
		if !eof && k == len(buf) && k < c.max {
			continue // need more data to decide
		}
		if err := fn(buf[:k]); err != nil {
			return err
		}
		buf = append(buf[:0], buf[k:]...)
	}
}
