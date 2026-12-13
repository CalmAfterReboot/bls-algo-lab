// Package pebblekv implements lsm.KV on CockroachDB Pebble, the production
// LSM engine behind CockroachDB. The in-repo internal/storage/lsm package
// teaches the algorithm; this is what to run.
//
// Verified against github.com/cockroachdb/pebble/v2 v2.1.7 source:
// open.go:81 Open(dirname string, opts *Options) (*DB, error);
// db.go:643 Set(key, value []byte, opts *WriteOptions) error;
// db.go:546 Get(key []byte) ([]byte, io.Closer, error) (the slice is only
// valid until the Closer is closed, so it is copied); db.go:657 Delete;
// db.go:55 ErrNotFound; options.go:370 Sync = &WriteOptions{Sync: true}.
//
// Every write uses pebble.Sync: the WAL is fsynced before the call returns,
// which is what lsm.KV callers expect from Put. Use pebble.NoSync only for
// data you can rebuild.
package pebblekv

import (
	"bytes"
	"context"
	"errors"

	"github.com/cockroachdb/pebble/v2"
)

// KV is a Pebble-backed key-value store.
type KV struct{ db *pebble.DB }

// Open opens (or creates) a Pebble store in dir. opts may be nil.
func Open(dir string, opts *pebble.Options) (*KV, error) {
	db, err := pebble.Open(dir, opts)
	if err != nil {
		return nil, err
	}
	return &KV{db: db}, nil
}

// Put implements lsm.KV.
func (k *KV) Put(ctx context.Context, key, value []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return k.db.Set(key, value, pebble.Sync)
}

// Get implements lsm.KV.
func (k *KV) Get(ctx context.Context, key []byte) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	v, closer, err := k.db.Get(key)
	if errors.Is(err, pebble.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	out := bytes.Clone(v)
	return out, true, closer.Close()
}

// Delete implements lsm.KV (writes a tombstone).
func (k *KV) Delete(ctx context.Context, key []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return k.db.Delete(key, pebble.Sync)
}

// Close flushes and closes the store.
func (k *KV) Close() error { return k.db.Close() }
