package mst_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/mst"
)

func e(a, b string, w float64) mst.Edge { return mst.Edge{A: a, B: b, Weight: w} }

func TestKruskal(t *testing.T) {
	edges := []mst.Edge{
		e("a", "b", 4), e("a", "c", 1), e("b", "c", 2), e("b", "d", 5), e("c", "d", 8), e("d", "e", 3),
	}
	tree, total, spans := mst.Kruskal(edges)
	if !spans || total != 11 || len(tree) != 4 {
		t.Fatalf("tree %v total %v spans %v", tree, total, spans)
	}
	_, _, spans = mst.Kruskal([]mst.Edge{e("a", "b", 1), e("c", "d", 1)})
	if spans {
		t.Fatal("disconnected graph cannot span")
	}
}

// ExampleKruskal plans the cheapest fibre interconnect between school sites
// (costs in £k).
func ExampleKruskal() {
	links := []mst.Edge{
		e("HQ", "North", 30), e("HQ", "South", 22), e("North", "South", 15),
		e("South", "West", 18), e("North", "West", 40),
	}
	tree, total, _ := mst.Kruskal(links)
	for _, l := range tree {
		fmt.Println(l.A, "-", l.B, l.Weight)
	}
	fmt.Println("total", total)
	// Output:
	// North - South 15
	// South - West 18
	// HQ - South 22
	// total 55
}
