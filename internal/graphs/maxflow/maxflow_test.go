package maxflow_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/maxflow"
)

func TestCLRSNetwork(t *testing.T) {
	n := maxflow.New()
	for _, e := range []struct {
		from, to string
		c        float64
	}{
		{"s", "v1", 16}, {"s", "v2", 13}, {"v1", "v3", 12}, {"v2", "v1", 4},
		{"v2", "v4", 14}, {"v3", "v2", 9}, {"v3", "t", 20}, {"v4", "v3", 7}, {"v4", "t", 4},
	} {
		n.AddEdge(e.from, e.to, e.c)
	}
	flow, cut, err := n.MaxFlow(context.Background(), "s", "t")
	if err != nil || flow != 23 {
		t.Fatalf("flow %v err %v", flow, err)
	}
	sum := 0.0
	for _, e := range cut {
		sum += e.Capacity
	}
	if sum != flow {
		t.Fatalf("cut capacity %v must equal max flow %v (cut %v)", sum, flow, cut)
	}
}

// ExampleNetwork_MaxFlow finds the minimum set of access edges to remove so
// that nothing internet-facing reaches the domain controller.
func ExampleNetwork_MaxFlow() {
	n := maxflow.New()
	for _, e := range [][2]string{
		{"internet", "vpn"}, {"internet", "webapp"},
		{"vpn", "jumpbox"}, {"webapp", "jumpbox"}, {"webapp", "sql"},
		{"jumpbox", "dc"}, {"sql", "dc"},
	} {
		n.AddEdge(e[0], e[1], 1) // unit capacity per grant/rule
	}
	flow, cut, _ := n.MaxFlow(context.Background(), "internet", "dc")
	fmt.Println("edges to cut:", flow)
	for _, e := range cut {
		fmt.Println(" ", e.From, "->", e.To)
	}
	// Output:
	// edges to cut: 2
	//   internet -> vpn
	//   internet -> webapp
}
