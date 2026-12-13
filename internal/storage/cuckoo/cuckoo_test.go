package cuckoo_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/cuckoo"
)

func TestInsertLookupDelete(t *testing.T) {
	f := cuckoo.New(10_000, randx.NewDeterministic(3))
	for i := range 9_000 {
		if !f.Insert(fmt.Appendf(nil, "jti-%d", i)) {
			t.Fatalf("insert %d failed below capacity", i)
		}
	}
	for i := range 9_000 {
		if !f.Lookup(fmt.Appendf(nil, "jti-%d", i)) {
			t.Fatalf("false negative %d", i)
		}
	}
	for i := range 4_500 {
		if !f.Delete(fmt.Appendf(nil, "jti-%d", i)) {
			t.Fatalf("delete %d failed", i)
		}
	}
	if f.Count() != 4_500 {
		t.Fatalf("count %d", f.Count())
	}
	for i := 4_500; i < 9_000; i++ {
		if !f.Lookup(fmt.Appendf(nil, "jti-%d", i)) {
			t.Fatalf("delete of other items broke %d", i)
		}
	}
	fp := 0
	for i := range 20_000 {
		if f.Lookup(fmt.Appendf(nil, "never-%d", i)) {
			fp++
		}
	}
	if rate := float64(fp) / 20_000; rate > 0.05 {
		t.Fatalf("false positive rate %.3f", rate)
	}
}

func TestFullFilterRefusesWithoutLosingItems(t *testing.T) {
	f := cuckoo.New(8, randx.NewDeterministic(9))
	var stored []string
	for i := range 1000 {
		k := fmt.Sprint(i)
		if !f.Insert([]byte(k)) {
			break
		}
		stored = append(stored, k)
	}
	for _, k := range stored {
		if !f.Lookup([]byte(k)) {
			t.Fatalf("item %s lost when the filter filled", k)
		}
	}
}

// ExampleFilter is a revoked-token deny-list: tokens are removed when they
// expire naturally, which a Bloom filter cannot do.
func ExampleFilter() {
	var revoked cuckoo.Set = cuckoo.New(100_000, randx.NewSeeded()) // or seiflotfy.New(100_000)
	revoked.Insert([]byte("jti:7f3a"))
	fmt.Println(revoked.Lookup([]byte("jti:7f3a")))
	revoked.Delete([]byte("jti:7f3a")) // token expired
	fmt.Println(revoked.Lookup([]byte("jti:7f3a")))
	// Output:
	// true
	// false
}
