package crdt_test

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/crdt"
)

func TestGCounterConvergesUnderAnyMergeOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	replicas := []crdt.GCounter{{}, {}, {}}
	for range 300 {
		i := r.IntN(3)
		replicas[i].Inc(fmt.Sprint("r", i), 1)
		a, b := r.IntN(3), r.IntN(3)
		replicas[a].Merge(maps.Clone(replicas[b])) // random gossip, repeats allowed
	}
	for range 2 { // final anti-entropy rounds
		for a := range replicas {
			for b := range replicas {
				replicas[a].Merge(replicas[b])
			}
		}
	}
	if replicas[0].Value() != 300 || replicas[1].Value() != 300 || replicas[2].Value() != 300 {
		t.Fatalf("values %d %d %d", replicas[0].Value(), replicas[1].Value(), replicas[2].Value())
	}
}

func TestORSetAddWins(t *testing.T) {
	a, b := crdt.NewORSet[string]("a"), crdt.NewORSet[string]("b")
	a.Add("flag:new-ui")
	b.Merge(a)
	b.Remove("flag:new-ui") // b removes what it saw
	a.Add("flag:new-ui")    // concurrently, a re-adds
	a.Merge(b)
	b.Merge(a)
	if !a.Contains("flag:new-ui") || !b.Contains("flag:new-ui") {
		t.Fatal("concurrent add must survive the observed remove")
	}
}

// ExamplePNCounter keeps an active-session count in two regions without a
// coordinator.
func ExamplePNCounter() {
	uk, eu := crdt.NewPNCounter(), crdt.NewPNCounter()
	uk.Add("uk", 5)
	eu.Add("eu", 3)
	eu.Add("eu", -1)
	uk.Merge(eu)
	eu.Merge(uk)
	fmt.Println(uk.Value(), eu.Value())
	// Output: 7 7
}
