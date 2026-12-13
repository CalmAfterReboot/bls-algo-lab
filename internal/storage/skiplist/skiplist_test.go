package skiplist_test

import (
	"fmt"
	"sort"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/skiplist"
)

func TestMatchesSortedMap(t *testing.T) {
	r := randx.NewDeterministic(42)
	l := skiplist.New[int, int](r)
	ref := map[int]int{}
	for i := range 5000 {
		k := r.IntN(2000)
		switch i % 3 {
		case 0, 1:
			l.Set(k, i)
			ref[k] = i
		case 2:
			_, had := ref[k]
			if l.Delete(k) != had {
				t.Fatalf("delete %d mismatch", k)
			}
			delete(ref, k)
		}
	}
	if l.Len() != len(ref) {
		t.Fatalf("len %d vs %d", l.Len(), len(ref))
	}
	var keys []int
	l.All(func(k, v int) bool {
		if ref[k] != v {
			t.Fatalf("value mismatch at %d", k)
		}
		keys = append(keys, k)
		return true
	})
	if !sort.IntsAreSorted(keys) {
		t.Fatal("iteration not ordered")
	}
}

// ExampleList keeps per-host latency metrics ordered for range queries.
func ExampleList() {
	m := skiplist.New[string, int](randx.NewSeeded()) // or skipmapx for lock-free reads
	for _, h := range []struct {
		host string
		ms   int
	}{{"web-03", 41}, {"db-01", 7}, {"web-01", 19}, {"web-02", 23}} {
		m.Set(h.host, h.ms)
	}
	m.Ascend("web-", "web.", func(k string, v int) bool { fmt.Println(k, v); return true })
	// Output:
	// web-01 19
	// web-02 23
	// web-03 41
}
