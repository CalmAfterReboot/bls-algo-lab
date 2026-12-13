package bloom_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom"
)

func TestNoFalseNegativesAndFPRate(t *testing.T) {
	f, err := bloom.NewWithEstimates(10_000, 0.01)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 10_000 {
		f.Add(fmt.Appendf(nil, "ioc-%d", i))
	}
	for i := range 10_000 {
		if !f.Test(fmt.Appendf(nil, "ioc-%d", i)) {
			t.Fatalf("false negative for ioc-%d", i)
		}
	}
	fp := 0
	for i := range 100_000 {
		if f.Test(fmt.Appendf(nil, "clean-%d", i)) {
			fp++
		}
	}
	if rate := float64(fp) / 100_000; rate > 0.02 {
		t.Fatalf("FP rate %.4f well above the 1%% target", rate)
	}
	s := f.Stats()
	if s.Hashes != 7 || s.Bits != 95851 {
		t.Fatalf("sizing m=%d k=%d (expected m=95851, k=7 for n=10k p=1%%)", s.Bits, s.Hashes)
	}
}

func TestOverfillIsDetected(t *testing.T) {
	f, _ := bloom.NewWithEstimates(100, 0.01)
	for i := range 1000 {
		f.Add(fmt.Appendf(nil, "%d", i))
	}
	if !f.OverCapacity() || f.Stats().EstimatedFP < 0.5 {
		t.Fatalf("overfilled filter should report it: %+v", f.Stats())
	}
}

type feed map[string]bool

func (f feed) Contains(_ context.Context, s string) (bool, error) { return f[s], nil }

// ExampleChecker screens DNS queries against a threat feed; only "maybe"
// answers hit the authoritative store.
func ExampleChecker() {
	ctx := context.Background()
	f, _ := bloom.NewWithEstimates(1_000_000, 0.001)
	authoritative := feed{"evil-c2.example": true}
	for ioc := range authoritative {
		f.Add([]byte(ioc))
	}
	chk := bloom.NewChecker(f, authoritative) // or bitsandblooms.New(1e6, 0.001)
	for _, q := range []string{"evil-c2.example", "intranet.local"} {
		bad, _ := chk.IsMalicious(ctx, q)
		fmt.Println(q, bad)
	}
	// Output:
	// evil-c2.example true
	// intranet.local false
}
