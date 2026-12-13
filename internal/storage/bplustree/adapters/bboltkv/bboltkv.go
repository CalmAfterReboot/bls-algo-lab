// Package bboltkv implements bplustree.KV on go.etcd.io/bbolt, the on-disk
// B+ tree that stores Kubernetes state in etcd.
//
// Verified against bbolt v1.5.0 source: db.go:178 Open(path string,
// mode os.FileMode, options *Options) (*DB, error), :905 Update and :936 View
// (func(*Tx) error), tx.go:125 CreateBucketIfNotExists, bucket.go:452
// Put(key, value []byte) error and :433 Get(key []byte) []byte (the returned
// slice is only valid inside the transaction, so it is copied).
package bboltkv

import (
	"context"
	"path/filepath"
	"slices"

	bolt "go.etcd.io/bbolt"
)

// KV is a single-bucket bbolt store.
type KV struct {
	db     *bolt.DB
	bucket []byte
}

// Open opens (or creates) dir/name with 0600 permissions.
func Open(dir, name, bucket string) (*KV, error) {
	db, err := bolt.Open(filepath.Join(dir, name), 0o600, nil)
	if err != nil {
		return nil, err
	}
	b := []byte(bucket)
	if err := db.Update(func(tx *bolt.Tx) error { _, err := tx.CreateBucketIfNotExists(b); return err }); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &KV{db: db, bucket: b}, nil
}

// Close closes the database file.
func (k *KV) Close() error { return k.db.Close() }

// Put implements bplustree.KV.
func (k *KV) Put(ctx context.Context, key, value []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return k.db.Update(func(tx *bolt.Tx) error { return tx.Bucket(k.bucket).Put(key, value) })
}

// Get implements bplustree.KV.
func (k *KV) Get(ctx context.Context, key []byte) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	var out []byte
	err := k.db.View(func(tx *bolt.Tx) error {
		if v := tx.Bucket(k.bucket).Get(key); v != nil {
			out = slices.Clone(v)
		}
		return nil
	})
	return out, out != nil, err
}
