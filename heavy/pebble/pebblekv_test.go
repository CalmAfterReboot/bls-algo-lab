package pebblekv_test

import (
	"context"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/heavy/pebble"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/lsm"
)

func TestImplementsKV(t *testing.T) {
	db, err := pebblekv.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var kv lsm.KV = db // compile-time check that the adapter satisfies the port
	ctx := context.Background()
	if err := kv.Put(ctx, []byte("device:sw-01"), []byte("10.0.0.1")); err != nil {
		t.Fatal(err)
	}
	v, ok, err := kv.Get(ctx, []byte("device:sw-01"))
	if err != nil || !ok || string(v) != "10.0.0.1" {
		t.Fatalf("got %q %v %v", v, ok, err)
	}
	if err := kv.Delete(ctx, []byte("device:sw-01")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := kv.Get(ctx, []byte("device:sw-01")); ok {
		t.Fatal("deleted key still present")
	}
}
