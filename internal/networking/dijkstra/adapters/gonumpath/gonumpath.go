// Package gonumpath runs dijkstra queries through gonum.
//
// Verified against gonum.org/v1/gonum v0.17.0 source: graph/path
// DijkstraFrom(u graph.Node, g traverse.Graph) Shortest and
// (Shortest).To(vid int64) (path []graph.Node, weight float64);
// graph/simple NewWeightedDirectedGraph(self, absent float64).
// Weights are validated first because gonum's Dijkstra is only defined for
// non-negative weights.
package gonumpath

import (
	"context"
	"math"

	"gonum.org/v1/gonum/graph/path"
	"gonum.org/v1/gonum/graph/simple"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/dijkstra"
)

// ShortestPath has the same contract as dijkstra.ShortestPath.
func ShortestPath(ctx context.Context, g dijkstra.MapGraph, src, dst string) ([]string, float64, error) {
	ids := map[string]int64{}
	names := map[int64]string{}
	id := func(n string) int64 {
		if v, ok := ids[n]; ok {
			return v
		}
		v := int64(len(ids))
		ids[n], names[v] = v, n
		return v
	}
	wg := simple.NewWeightedDirectedGraph(0, math.Inf(1))
	for from, edges := range g {
		if wg.Node(id(from)) == nil { // AddNode panics on an existing ID
			wg.AddNode(simple.Node(id(from)))
		}
		for _, e := range edges {
			if e.Weight < 0 {
				return nil, 0, dijkstra.ErrNegativeWeight
			}
			wg.SetWeightedEdge(wg.NewWeightedEdge(simple.Node(id(from)), simple.Node(id(e.To)), e.Weight))
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	s, ok := ids[src]
	d, ok2 := ids[dst]
	if !ok || !ok2 {
		return nil, 0, dijkstra.ErrUnreachable
	}
	nodes, w := path.DijkstraFrom(simple.Node(s), wg).To(d)
	if len(nodes) == 0 {
		return nil, 0, dijkstra.ErrUnreachable
	}
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = names[n.ID()]
	}
	return out, w, nil
}
