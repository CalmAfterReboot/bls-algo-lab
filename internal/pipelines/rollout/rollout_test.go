package rollout_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/rollout"
)

func TestStickyMonotonicAndProportional(t *testing.T) {
	in10, in50 := 0, 0
	for i := range 100_000 {
		id := fmt.Sprintf("device-%d", i)
		a := rollout.Enabled("exp-7", "new-vpn-profile", id, 1000)
		if a != rollout.Enabled("exp-7", "new-vpn-profile", id, 1000) {
			t.Fatal("not sticky")
		}
		b := rollout.Enabled("exp-7", "new-vpn-profile", id, 5000)
		if a && !b {
			t.Fatal("raising the percentage removed an entity")
		}
		if a {
			in10++
		}
		if b {
			in50++
		}
	}
	if in10 < 9_500 || in10 > 10_500 || in50 < 49_000 || in50 > 51_000 {
		t.Fatalf("10%%=%d 50%%=%d", in10, in50)
	}
}

func TestSaltDecorrelatesFeatures(t *testing.T) {
	both := 0
	for i := range 100_000 {
		id := fmt.Sprint(i)
		if rollout.Enabled("s1", "f1", id, 1000) && rollout.Enabled("s2", "f2", id, 1000) {
			both++
		}
	}
	if both < 700 || both > 1300 { // independent: 10% x 10% = 1%
		t.Fatalf("overlap %d", both)
	}
}

// ExamplePlan stages an Intune-style policy across school sites.
func ExamplePlan() {
	plan := rollout.Plan{Salt: "2026-11", Feature: "bitlocker-xts256", Rings: []rollout.Ring{
		{Name: "ring0-it", BasisPoints: 100}, {Name: "ring1-pilot", BasisPoints: 1000},
		{Name: "ring2-broad", BasisPoints: 5000}, {Name: "ring3-all", BasisPoints: 10_000},
	}}
	counts := map[string]int{}
	for i := range 10_000 {
		counts[plan.RingOf(fmt.Sprintf("site-%d", i))]++
	}
	fmt.Println(counts["ring0-it"] > 50, counts["ring3-all"] > 4500, plan.RingOf("site-1") == plan.RingOf("site-1"))
	// Output: true true true
}
