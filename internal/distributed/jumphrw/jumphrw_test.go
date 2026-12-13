package jumphrw_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/jumphrw"
)

func TestJumpMonotoneAndBalanced(t *testing.T) {
	counts := make([]int, 10)
	moved := 0
	for i := range 100_000 {
		k := jumphrw.KeyHash(fmt.Sprintf("obj-%d", i))
		a, b := jumphrw.Jump(k, 10), jumphrw.Jump(k, 11)
		counts[a]++
		if a != b {
			moved++
			if b != 10 {
				t.Fatalf("key moved to old bucket %d", b)
			}
		}
	}
	for i, c := range counts {
		if c < 9_000 || c > 11_000 {
			t.Fatalf("bucket %d has %d keys", i, c)
		}
	}
	if f := float64(moved) / 100_000; f < 0.07 || f > 0.11 { // expect 1/11 ≈ 9.1%
		t.Fatalf("moved %.3f", f)
	}
}

func TestRendezvousRemovalOnlyMovesOwnedKeys(t *testing.T) {
	all := []jumphrw.Node{{Name: "a", Weight: 1}, {Name: "b", Weight: 1}, {Name: "c", Weight: 1}}
	without := all[:2]
	for i := range 10_000 {
		k := fmt.Sprint(i)
		before, _ := jumphrw.Rendezvous(all, k)
		after, _ := jumphrw.Rendezvous(without, k)
		if before != "c" && before != after {
			t.Fatalf("key %s moved from %s to %s", k, before, after)
		}
	}
}

// ExampleRendezvous assigns tenant telemetry to collectors; the bigger
// collector gets twice the share.
func ExampleRendezvous() {
	collectors := []jumphrw.Node{{Name: "col-1", Weight: 1}, {Name: "col-2", Weight: 2}}
	share := map[string]int{}
	for i := range 30_000 {
		n, _ := jumphrw.Rendezvous(collectors, fmt.Sprintf("tenant-%d", i))
		share[n]++
	}
	fmt.Println(share["col-2"] > 19_000 && share["col-2"] < 21_000)
	// Output: true
}
