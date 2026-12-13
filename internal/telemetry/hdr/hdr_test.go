package hdr_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/telemetry/hdr"
)

func TestQuantilesWithinPrecision(t *testing.T) {
	h, err := hdr.New(3_600_000, 3) // up to 1 hour in ms
	if err != nil {
		t.Fatal(err)
	}
	for v := int64(1); v <= 100_000; v++ {
		_ = h.Record(v)
	}
	for _, c := range []struct {
		q    float64
		want int64
	}{{50, 50_000}, {99, 99_000}, {99.9, 99_900}, {100, 100_000}} {
		got := h.Quantile(c.q)
		if rel := math.Abs(float64(got-c.want)) / float64(c.want); rel > 0.001 {
			t.Errorf("p%v = %d want %d (rel err %.5f)", c.q, got, c.want, rel)
		}
	}
	if err := h.Record(-1); err == nil {
		t.Fatal("negative value must be rejected")
	}
}

func TestMergeVersusAveragingP99(t *testing.T) {
	fast, _ := hdr.New(60_000, 3)
	slow, _ := hdr.New(60_000, 3)
	for range 9_900 {
		_ = fast.Record(10)
	}
	for range 100 {
		_ = slow.Record(5_000) // one bad node, 1% of fleet traffic
	}
	avg := (fast.Quantile(99) + slow.Quantile(99)) / 2
	fleet, _ := hdr.New(60_000, 3)
	_ = fleet.Merge(fast)
	_ = fleet.Merge(slow)
	if p := fleet.Quantile(99); p != 10 || avg < 2000 {
		t.Fatalf("merged p99 %d, averaged %d", p, avg)
	}
	if p := fleet.Quantile(99.5); p < 4990 {
		t.Fatalf("merged p99.5 should expose the slow node, got %d", p)
	}
}

// ExampleHistogram records request latencies in a handler and reports SLOs.
func ExampleHistogram() {
	lat, _ := hdr.New(30_000, 3) // ms; or the hdrhistogram adapter
	for i := range 1000 {
		ms := int64(20)
		if i%100 == 0 {
			ms = 900 // 1% slow requests
		}
		_ = lat.Record(ms)
	}
	fmt.Println("p50", lat.Quantile(50), "p99", lat.Quantile(99), "p99.9", lat.Quantile(99.9))
	// Output: p50 20 p99 20 p99.9 900
}
