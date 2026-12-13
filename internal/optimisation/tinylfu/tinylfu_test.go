package tinylfu_test

import (
	"container/list"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/tinylfu"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

// lru is a plain LRU used only as the comparison baseline.
type lru struct {
	cap   int
	ll    *list.List
	items map[int]*list.Element
}

func (l *lru) Get(k int) (int, bool) {
	if el, ok := l.items[k]; ok {
		l.ll.MoveToFront(el)
		return k, true
	}
	return 0, false
}

func (l *lru) Set(k, v int) {
	if _, ok := l.items[k]; ok {
		return
	}
	l.items[k] = l.ll.PushFront(k)
	if l.ll.Len() > l.cap {
		old := l.ll.Back()
		l.ll.Remove(old)
		delete(l.items, old.Value.(int))
	}
}

func hitRateAfterScan(c tinylfu.Cache[int, int]) float64 {
	get := func(k int) {
		if _, ok := c.Get(k); !ok {
			c.Set(k, k)
		}
	}
	for range 20 { // warm a hot set of 500 keys
		for k := range 500 {
			get(k)
		}
	}
	for k := 1_000_000; k < 1_005_000; k++ { // nightly export: 5,000 one-off keys
		get(k)
	}
	hits := 0
	for k := range 500 {
		if _, ok := c.Get(k); ok {
			hits++
		}
	}
	return float64(hits) / 500
}

func TestScanResistance(t *testing.T) {
	w := hitRateAfterScan(tinylfu.New[int, int](1000, 0, clock.System{}))
	l := hitRateAfterScan(&lru{cap: 1000, ll: list.New(), items: map[int]*list.Element{}})
	if w < 0.95 || l > 0.05 {
		t.Fatalf("W-TinyLFU kept %.2f of the hot set, LRU %.2f", w, l)
	}
}

func TestTTL(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	c := tinylfu.New[string, string](100, time.Minute, clk)
	c.Set("jwks", "keys")
	clk.Advance(61 * time.Second)
	if _, ok := c.Get("jwks"); ok {
		t.Fatal("expired entry served")
	}
}

// ExampleTinyLFU caches directory lookups in front of a slow identity API.
func ExampleTinyLFU() {
	var users tinylfu.Cache[string, string] = tinylfu.New[string, string](10_000, 5*time.Minute, clock.System{}) // or otterv2.New
	users.Set("alice@trust.example", "Staff;Science")
	group, ok := users.Get("alice@trust.example")
	fmt.Println(group, ok)
	// Output: Staff;Science true
}
