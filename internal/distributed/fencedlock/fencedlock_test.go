package fencedlock_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/fencedlock"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestZombieWriterIsFenced(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFake(time.Unix(0, 0))
	var locks fencedlock.Locker = fencedlock.NewMemoryLocker(clk, 15*time.Second)
	state := fencedlock.NewStore()

	a, err := locks.TryAcquire(ctx, "tfstate/prod")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := locks.TryAcquire(ctx, "tfstate/prod"); !errors.Is(err, fencedlock.ErrHeld) {
		t.Fatal("second holder while lease live")
	}
	clk.Advance(20 * time.Second) // worker A stalls in a GC pause; its lease expires
	b, err := locks.TryAcquire(ctx, "tfstate/prod")
	if err != nil || b.Token() <= a.Token() {
		t.Fatalf("B should get a higher token: %v", err)
	}
	if err := state.Write(ctx, "tfstate/prod", b.Token(), []byte("serial=42")); err != nil {
		t.Fatal(err)
	}
	// A wakes up and tries to write its stale plan.
	if err := state.Write(ctx, "tfstate/prod", a.Token(), []byte("serial=41")); !errors.Is(err, fencedlock.ErrStaleToken) {
		t.Fatalf("zombie write must be rejected, got %v", err)
	}
	if string(state.Read("tfstate/prod")) != "serial=42" {
		t.Fatal("fresh state overwritten")
	}
}

// ExampleStore is a pipeline step that must not run twice concurrently.
func ExampleStore() {
	ctx := context.Background()
	locks := fencedlock.NewMemoryLocker(clock.System{}, time.Minute) // etcd adapter across runners
	store := fencedlock.NewStore()

	lease, err := locks.TryAcquire(ctx, "backup/nightly")
	if err != nil {
		fmt.Println("another runner holds the lock")
		return
	}
	defer lease.Release(ctx)
	fmt.Println(store.Write(ctx, "backup/manifest", lease.Token(), []byte("run-2026-11-25")))
	// Output: <nil>
}
