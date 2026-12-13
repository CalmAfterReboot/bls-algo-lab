// Package wal is a segmented, checksummed write-ahead log.
//
// Every mutation is appended and (with SyncEveryWrite) fsynced before the
// caller applies it, so a crash loses nothing acknowledged. Records are
// framed as [uint32 length][uint32 CRC-32C][payload]. On Open, the last
// segment is scanned and truncated at the first torn or corrupt record (a
// crash mid-write); corruption in an older, sealed segment is an error,
// because silently skipping it would lose acknowledged data. Segments roll
// over at SegmentBytes, and TruncateBefore deletes whole segments once a
// checkpoint makes them unnecessary: a WAL that is never truncated fills the
// disk. Paths are built with path/filepath, so it runs on Linux, macOS and
// Windows.
package wal

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrCorrupt reports damage in a sealed segment.
	ErrCorrupt = Error("wal: corrupt sealed segment")
	// ErrTooLarge rejects records above MaxRecord.
	ErrTooLarge = Error("wal: record too large")
)

const header = 8

// Options tune durability and segment size.
type Options struct {
	SyncEveryWrite bool  // fsync after each Append (durable); false relies on the OS page cache
	SegmentBytes   int64 // roll to a new segment beyond this size (default 64 MiB)
	MaxRecord      int   // largest accepted payload (default 16 MiB)
}

type segment struct {
	first uint64 // index of the first record
	path  string
}

// Log is a goroutine-safe WAL. Indexes start at 1.
type Log struct {
	mu   sync.Mutex
	dir  string
	opts Options
	crc  *crc32.Table
	segs []segment
	f    *os.File
	size int64
	next uint64
}

// Open opens or creates a log in dir, recovering from a torn tail.
func Open(dir string, opts Options) (*Log, error) {
	if opts.SegmentBytes <= 0 {
		opts.SegmentBytes = 64 << 20
	}
	if opts.MaxRecord <= 0 {
		opts.MaxRecord = 16 << 20
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("wal: %w", err)
	}
	l := &Log{dir: dir, opts: opts, crc: crc32.MakeTable(crc32.Castagnoli), next: 1}
	names, err := filepath.Glob(filepath.Join(dir, "*.wal"))
	if err != nil {
		return nil, fmt.Errorf("wal: %w", err)
	}
	for _, p := range names {
		first, err := strconv.ParseUint(strings.TrimSuffix(filepath.Base(p), ".wal"), 10, 64)
		if err == nil {
			l.segs = append(l.segs, segment{first: first, path: p})
		}
	}
	sort.Slice(l.segs, func(i, j int) bool { return l.segs[i].first < l.segs[j].first })
	if len(l.segs) == 0 {
		return l, l.roll()
	}
	for i, s := range l.segs {
		last := i == len(l.segs)-1
		n, good, err := l.scan(s.path, nil)
		if err != nil && !last {
			return nil, fmt.Errorf("%w: %s: %v", ErrCorrupt, s.path, err)
		}
		l.next = s.first + n
		if last {
			if err := os.Truncate(s.path, good); err != nil {
				return nil, fmt.Errorf("wal: truncate torn tail: %w", err)
			}
			if l.f, err = os.OpenFile(s.path, os.O_WRONLY|os.O_APPEND, 0o600); err != nil {
				return nil, fmt.Errorf("wal: %w", err)
			}
			l.size = good
		}
	}
	return l, nil
}

// scan reads records, calling fn for each, and returns the record count,
// the offset after the last good record and the first framing error.
func (l *Log) scan(path string, fn func([]byte) error) (uint64, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var n uint64
	var off int64
	var h [header]byte
	for {
		if _, err := io.ReadFull(r, h[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return n, off, nil
			}
			return n, off, err
		}
		size := binary.LittleEndian.Uint32(h[:4])
		if int(size) > l.opts.MaxRecord {
			return n, off, ErrTooLarge
		}
		buf := make([]byte, size)
		if _, err := io.ReadFull(r, buf); err != nil {
			return n, off, err
		}
		if crc32.Checksum(buf, l.crc) != binary.LittleEndian.Uint32(h[4:]) {
			return n, off, Error("wal: checksum mismatch")
		}
		if fn != nil {
			if err := fn(buf); err != nil {
				return n, off, err
			}
		}
		n++
		off += header + int64(size)
	}
}

func (l *Log) roll() error {
	if l.f != nil {
		if err := l.f.Sync(); err != nil {
			return fmt.Errorf("wal: %w", err)
		}
		_ = l.f.Close()
	}
	p := filepath.Join(l.dir, fmt.Sprintf("%020d.wal", l.next))
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("wal: %w", err)
	}
	l.f, l.size = f, 0
	l.segs = append(l.segs, segment{first: l.next, path: p})
	return nil
}

// Append writes one record and returns its index.
func (l *Log) Append(ctx context.Context, payload []byte) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(payload) > l.opts.MaxRecord {
		return 0, ErrTooLarge
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size >= l.opts.SegmentBytes {
		if err := l.roll(); err != nil {
			return 0, err
		}
	}
	rec := make([]byte, header+len(payload))
	binary.LittleEndian.PutUint32(rec[:4], uint32(len(payload)))
	binary.LittleEndian.PutUint32(rec[4:8], crc32.Checksum(payload, l.crc))
	copy(rec[header:], payload)
	if _, err := l.f.Write(rec); err != nil {
		return 0, fmt.Errorf("wal: write: %w", err)
	}
	if l.opts.SyncEveryWrite {
		if err := l.f.Sync(); err != nil {
			return 0, fmt.Errorf("wal: fsync: %w", err)
		}
	}
	l.size += int64(len(rec))
	idx := l.next
	l.next++
	return idx, nil
}

// Replay calls fn for every record from index from onwards.
func (l *Log) Replay(ctx context.Context, from uint64, fn func(index uint64, payload []byte) error) error {
	l.mu.Lock()
	segs := append([]segment(nil), l.segs...)
	l.mu.Unlock()
	for _, s := range segs {
		idx := s.first
		_, _, err := l.scan(s.path, func(p []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			defer func() { idx++ }()
			if idx < from {
				return nil
			}
			return fn(idx, p)
		})
		if err != nil {
			return fmt.Errorf("wal: replay %s: %w", s.path, err)
		}
	}
	return nil
}

// TruncateBefore deletes sealed segments whose records are all < index
// (call it after a snapshot/checkpoint at index).
func (l *Log) TruncateBefore(index uint64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	keep := l.segs[:0]
	for i, s := range l.segs {
		sealed := i < len(l.segs)-1
		if sealed && l.segs[i+1].first <= index {
			if err := os.Remove(s.path); err != nil {
				return fmt.Errorf("wal: %w", err)
			}
			continue
		}
		keep = append(keep, s)
	}
	l.segs = keep
	return nil
}

// Segments reports the number of segment files.
func (l *Log) Segments() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.segs)
}

// Close fsyncs and closes the active segment.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.f.Sync(); err != nil {
		return fmt.Errorf("wal: %w", err)
	}
	return l.f.Close()
}
