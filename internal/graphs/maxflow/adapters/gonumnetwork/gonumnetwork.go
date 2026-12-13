// Package gonumnetwork computes the max-flow value with gonum's Dinic.
//
// Verified against gonum.org/v1/gonum v0.17.0 source:
// graph/network MaxFlowDinic(g graph.WeightedDirected, s, t graph.Node, eps float64) float64.
// It returns the value only (no cut); the research notes say it panics if
// s == t or on reachable negative weights, so both are checked first.
package gonumnetwork

import (
	"math"

	"gonum.org/v1/gonum/graph/network"
	"gonum.org/v1/gonum/graph/simple"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/maxflow"
)

// MaxFlow returns the maximum flow from s to t.
func MaxFlow(edges []maxflow.Edge, s, t string) (float64, error) {
	if s == t {
		return 0, maxflow.ErrSameNode
	}
	ids := map[string]int64{}
	id := func(n string) simple.Node {
		if v, ok := ids[n]; ok {
			return simple.Node(v)
		}
		ids[n] = int64(len(ids))
		return simple.Node(ids[n])
	}
	g := simple.NewWeightedDirectedGraph(0, math.Inf(1))
	sum := map[[2]string]float64{}
	for _, e := range edges {
		if e.Capacity > 0 && e.From != e.To {
			sum[[2]string{e.From, e.To}] += e.Capacity
		}
	}
	for k, c := range sum {
		g.SetWeightedEdge(g.NewWeightedEdge(id(k[0]), id(k[1]), c))
	}
	return network.MaxFlowDinic(g, id(s), id(t), -1), nil
}
