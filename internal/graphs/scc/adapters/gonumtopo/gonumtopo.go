// Package gonumtopo computes SCCs with gonum.
//
// Verified against gonum.org/v1/gonum v0.17.0 source: graph/topo/tarjan.go
// TarjanSCC(g graph.Directed) [][]graph.Node and graph/simple
// NewDirectedGraph() *DirectedGraph (AddNode panics on an existing ID, so the
// builder checks Node(id) first).
package gonumtopo

import (
	"sort"

	"gonum.org/v1/gonum/graph/simple"
	"gonum.org/v1/gonum/graph/topo"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/scc"
)

// Tarjan returns SCCs (members sorted) via gonum.
func Tarjan(g scc.Graph) [][]string {
	dg := simple.NewDirectedGraph()
	ids := map[string]int64{}
	names := map[int64]string{}
	id := func(n string) int64 {
		if v, ok := ids[n]; ok {
			return v
		}
		v := int64(len(ids))
		ids[n], names[v] = v, n
		if dg.Node(v) == nil {
			dg.AddNode(simple.Node(v))
		}
		return v
	}
	for _, n := range g.Nodes() {
		u := id(n)
		for _, m := range g.Neighbours(n) {
			if v := id(m); u != v { // simple graphs reject self loops
				dg.SetEdge(dg.NewEdge(simple.Node(u), simple.Node(v)))
			}
		}
	}
	var out [][]string
	for _, comp := range topo.TarjanSCC(dg) {
		var c []string
		for _, n := range comp {
			c = append(c, names[n.ID()])
		}
		sort.Strings(c)
		out = append(out, c)
	}
	return out
}
