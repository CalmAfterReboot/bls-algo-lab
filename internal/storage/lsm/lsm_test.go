package lsm_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/lsm"
)

func TestShadowingTombstonesAndCompaction(t *testing.T) {
	ctx := context.Background()
	db := lsm.New(4, randx.NewDeterministic(1))
	for i := range 20 {
		_ = db.Put(ctx, fmt.Appendf(nil, "k%02d", i), []byte("v1"))
	}
	_ = db.Put(ctx, []byte("k03"), []byte("v2")) // newer version in a newer run
	_ = db.Delete(ctx, []byte("k05"))
	if v, ok, _ := db.Get(ctx, []byte("k03")); !ok || string(v) != "v2" {
		t.Fatalf("k03 = %q,%v want v2", v, ok)
	}
	if _, ok, _ := db.Get(ctx, []byte("k05")); ok {
		t.Fatal("tombstone must hide k05")
	}
	before := db.Stats()
	if before.Runs < 5 {
		t.Fatalf("expected several runs, got %d", before.Runs)
	}
	_ = db.Compact(ctx)
	if db.Stats().Runs != 1 {
		t.Fatal("compaction should leave one run")
	}
	if v, ok, _ := db.Get(ctx, []byte("k03")); !ok || string(v) != "v2" {
		t.Fatal("compaction lost the newest version")
	}
	if _, ok, _ := db.Get(ctx, []byte("k05")); ok {
		t.Fatal("compaction resurrected a deleted key")
	}
}

func TestBloomFiltersSkipRuns(t *testing.T) {
	ctx := context.Background()
	db := lsm.New(100, randx.NewDeterministic(2))
	for i := range 1000 {
		_ = db.Put(ctx, fmt.Appendf(nil, "key-%d", i), []byte("x"))
	}
	for i := range 100 {
		_, _, _ = db.Get(ctx, fmt.Appendf(nil, "missing-%d", i))
	}
	s := db.Stats()
	if s.BloomSkips < 900 { // 10 runs x 100 misses, ~1% false positives
		t.Fatalf("bloom skips %d, searches %d", s.BloomSkips, s.RunSearches)
	}
}

// ExampleDB stores telemetry samples behind the KV port; swap in
// heavy/pebble for a persistent engine.
func ExampleDB() {
	ctx := context.Background()
	var store lsm.KV = lsm.New(2, randx.NewSeeded())
	_ = store.Put(ctx, []byte("cpu/sw-core-01"), []byte("37"))
	_ = store.Put(ctx, []byte("cpu/sw-core-02"), []byte("12"))
	_ = store.Put(ctx, []byte("cpu/sw-core-01"), []byte("41"))
	v, ok, _ := store.Get(ctx, []byte("cpu/sw-core-01"))
	fmt.Println(string(v), ok)
	// Output: 41 true
}
