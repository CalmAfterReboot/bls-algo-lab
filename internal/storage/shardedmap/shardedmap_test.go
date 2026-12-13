package shardedmap_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/shardedmap"
)

func TestConcurrentWritesAreSafe(t *testing.T) {
	m := shardedmap.New[int, int](16, 0)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 10_000 {
				m.Set(g*10_000+i, i)
			}
		}()
	}
	wg.Wait()
	if m.Len() != 80_000 {
		t.Fatalf("len %d", m.Len())
	}
}

func TestCompactAfterMassDelete(t *testing.T) {
	m := shardedmap.New[int, string](4, 100_000)
	for i := range 100_000 {
		m.Set(i, "session")
	}
	for i := range 99_000 {
		m.Delete(i)
	}
	if got := m.Compact(4); got != 4 {
		t.Fatalf("rebuilt %d shards, want 4", got)
	}
	if v, ok := m.Get(99_500); !ok || v != "session" {
		t.Fatal("compaction lost live data")
	}
}

// ExampleMap is a session table shared by HTTP handlers.
func ExampleMap() {
	sessions := shardedmap.New[string, string](32, 10_000)
	sessions.Set("sess-1", "alice")
	user, ok := sessions.Get("sess-1")
	fmt.Println(user, ok, sessions.Len())
	// Output: alice true 1
}
