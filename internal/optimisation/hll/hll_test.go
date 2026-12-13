package hll_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/hll"
)

func relErr(got uint64, want int) float64 {
	return math.Abs(float64(got)-float64(want)) / float64(want)
}

func TestAccuracyAcrossRanges(t *testing.T) {
	for _, n := range []int{100, 10_000, 1_000_000} {
		s, _ := hll.New(14)
		for i := range n {
			s.Insert(fmt.Appendf(nil, "10.%d.%d.%d", i>>16&255, i>>8&255, i&255))
			s.Insert(fmt.Appendf(nil, "10.%d.%d.%d", i>>16&255, i>>8&255, i&255)) // duplicates do not count
		}
		if e := relErr(s.Estimate(), n); e > 0.03 {
			t.Errorf("n=%d estimate=%d err=%.3f", n, s.Estimate(), e)
		}
	}
}

func TestMergeIsUnion(t *testing.T) {
	a, _ := hll.New(14)
	b, _ := hll.New(14)
	for i := range 60_000 {
		a.Insert(fmt.Appendf(nil, "%d", i))
	}
	for i := 40_000; i < 100_000; i++ {
		b.Insert(fmt.Appendf(nil, "%d", i))
	}
	_ = a.Merge(b)
	if e := relErr(a.Estimate(), 100_000); e > 0.03 {
		t.Fatalf("union estimate %d", a.Estimate())
	}
	c, _ := hll.New(12)
	if a.Merge(c) == nil {
		t.Fatal("different precisions must not merge")
	}
}

// ExampleSketch counts unique source IPs during a flood in 16 KiB.
func ExampleSketch() {
	s, _ := hll.New(14) // or axiomhq.New14()
	for i := range 2_000_000 {
		s.Insert(fmt.Appendf(nil, "%d.%d.%d.%d", 100+i>>24&63, i>>16&255, i>>8&255, i&255))
	}
	est := s.Estimate()
	fmt.Println(s.SizeBytes(), est > 1_940_000 && est < 2_060_000)
	// Output: 16384 true
}
