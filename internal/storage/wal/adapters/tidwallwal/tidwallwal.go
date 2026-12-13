// Package tidwallwal wraps github.com/tidwall/wal behind the same
// Append/Replay/TruncateBefore shape as storage/wal.
//
// Verified against tidwall/wal v1.2.1 source: wal.go:143 Open(path string,
// opts *Options) (*Log, error), :333 Write(index uint64, data []byte) error
// (indexes must be sequential), :530 LastIndex, :512 FirstIndex, :646 Read,
// :762 TruncateFront(index uint64) error; Options.NoSync (wal.go:67-69)
// "disables fsync after writes", so it is left false here.
package tidwallwal

import (
	"context"

	"github.com/tidwall/wal"
)

// Log wraps a tidwall WAL. tidwall's Log has its own lock.
type Log struct{ l *wal.Log }

// Open opens dir with fsync after every write.
func Open(dir string) (*Log, error) {
	opts := *wal.DefaultOptions
	opts.NoSync = false
	l, err := wal.Open(dir, &opts)
	if err != nil {
		return nil, err
	}
	return &Log{l: l}, nil
}

// Append writes the next record.
func (w *Log) Append(ctx context.Context, payload []byte) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	last, err := w.l.LastIndex()
	if err != nil {
		return 0, err
	}
	return last + 1, w.l.Write(last+1, payload)
}

// Replay reads records from index from.
func (w *Log) Replay(ctx context.Context, from uint64, fn func(uint64, []byte) error) error {
	first, err := w.l.FirstIndex()
	if err != nil {
		return err
	}
	last, err := w.l.LastIndex()
	if err != nil {
		return err
	}
	for i := max(first, from); i <= last && first > 0; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		p, err := w.l.Read(i)
		if err != nil {
			return err
		}
		if err := fn(i, p); err != nil {
			return err
		}
	}
	return nil
}

// TruncateBefore drops records below index.
func (w *Log) TruncateBefore(index uint64) error { return w.l.TruncateFront(index) }

// Close closes the log.
func (w *Log) Close() error { return w.l.Close() }
