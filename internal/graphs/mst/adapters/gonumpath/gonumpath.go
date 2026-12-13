// Package gonumpath computes the MST weight with gonum.
//
// Verified against gonum.org/v1/gonum v0.17.0 source: graph/path
// Kruskal(dst WeightedBuilder, g UndirectedWeightLister) float64;
// graph/simple NewWeightedUndirectedGraph(self, absent float64).
package gonumpath

import (
	"math"

	"gonum.org/v1/gonum/graph/path"
	"gonum.org/v1/gonum/graph/simple"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/mst"
)

// Total returns the minimum spanning tree (or forest) weight.
func Total(edges []mst.Edge) float64 {
	ids := map[string]int64{}
	id := func(n string) simple.Node {
		if v, ok := ids[n]; ok {
			return simple.Node(v)
		}
		ids[n] = int64(len(ids))
		return simple.Node(ids[n])
	}
	g := simple.NewWeightedUndirectedGraph(0, math.Inf(1))
	for _, e := range edges {
		if e.A != e.B {
			g.SetWeightedEdge(g.NewWeightedEdge(id(e.A), id(e.B), e.Weight))
		}
	}
	dst := simple.NewWeightedUndirectedGraph(0, math.Inf(1))
	return path.Kruskal(dst, g)
}
