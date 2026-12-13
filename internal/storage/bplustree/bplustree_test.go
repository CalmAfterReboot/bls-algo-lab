package bplustree_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bplustree"
)

func TestRandomInsertsAndRange(t *testing.T) {
	tr := bplustree.New[int, int](8)
	r := rand.New(rand.NewPCG(1, 2))
	ref := map[int]int{}
	for i := range 20_000 {
		k := r.IntN(50_000)
		tr.Put(k, i)
		ref[k] = i
	}
	if tr.Len() != len(ref) {
		t.Fatalf("len %d vs %d", tr.Len(), len(ref))
	}
	for k, v := range ref {
		if got, ok := tr.Get(k); !ok || got != v {
			t.Fatalf("Get(%d)=%d,%v want %d", k, got, ok, v)
		}
	}
	prev, n := -1, 0
	tr.Range(1000, 2000, func(k, _ int) bool {
		if k <= prev || k < 1000 || k >= 2000 {
			t.Fatalf("range order broken at %d", k)
		}
		prev, n = k, n+1
		return true
	})
	want := 0
	for k := range ref {
		if k >= 1000 && k < 2000 {
			want++
		}
	}
	if n != want {
		t.Fatalf("range visited %d want %d", n, want)
	}
	if h := tr.Height(); h > 7 {
		t.Fatalf("height %d too tall for order 8", h)
	}
}

// ExampleTree indexes devices by hostname for prefix scans.
func ExampleTree() {
	idx := bplustree.New[string, string](64)
	for host, ip := range map[string]string{"sw-core-01": "10.10.0.1", "sw-core-02": "10.10.0.2", "fw-edge-01": "10.0.0.1"} {
		idx.Put(host, ip)
	}
	idx.Range("sw-", "sw.", func(h, ip string) bool { fmt.Println(h, ip); return true })
	var kv bplustree.KV = bplustree.NewMemKV(64) // or bboltkv.Open(...) for durability
	_ = kv.Put(context.Background(), []byte("schema"), []byte("v7"))
	v, _, _ := kv.Get(context.Background(), []byte("schema"))
	fmt.Println(string(v))
	// Output:
	// sw-core-01 10.10.0.1
	// sw-core-02 10.10.0.2
	// v7
}
