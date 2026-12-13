package hashring_test

import (
	"fmt"
	"hash/fnv"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/hashring"
)

func modulo(key string, n int) int {
	h := fnv.New64a()
	h.Write([]byte(key))
	return int(h.Sum64() % uint64(n))
}

func TestAddingNodeMovesAboutOneNth(t *testing.T) {
	r := hashring.New(160, nil)
	for i := range 7 {
		r.Add(fmt.Sprintf("cache-%d", i))
	}
	const keys = 20_000
	before := make([]string, keys)
	for i := range keys {
		before[i], _ = r.Locate(fmt.Sprintf("user:%d", i))
	}
	r.Add("cache-7")
	moved, modMoved := 0, 0
	for i := range keys {
		k := fmt.Sprintf("user:%d", i)
		if now, _ := r.Locate(k); now != before[i] {
			moved++
			if now != "cache-7" {
				t.Fatalf("key moved between old nodes: %s -> %s", before[i], now)
			}
		}
		if modulo(k, 7) != modulo(k, 8) {
			modMoved++
		}
	}
	if f := float64(moved) / keys; f < 0.08 || f > 0.18 {
		t.Fatalf("consistent hashing moved %.1f%% (expect ~12.5%%)", 100*f)
	}
	if f := float64(modMoved) / keys; f < 0.8 {
		t.Fatalf("modulo moved only %.1f%%", 100*f)
	}
}

// ExampleRing routes cache lookups to shards.
func ExampleRing() {
	shards := hashring.New(160, nil) // or buraksezer.New(...) for bounded loads
	for _, s := range []string{"redis-a:6379", "redis-b:6379", "redis-c:6379"} {
		shards.Add(s)
	}
	owner1, _ := shards.Locate("session:alice")
	owner2, _ := shards.Locate("session:alice")
	fmt.Println(owner1 == owner2)
	// Output: true
}
