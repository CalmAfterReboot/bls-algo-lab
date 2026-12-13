// Package gonumtopo orders a toposort.Graph with gonum.
//
// Verified against gonum.org/v1/gonum v0.17.0 source: graph/topo
// SortStabilized(g graph.Directed, order func([]graph.Node)) (sorted []graph.Node, err error)
// and tarjan.go:17 type Unorderable [][]graph.Node (returned as the error
// when cycles exist).
package gonumtopo

import (
	"errors"
	"sort"

	"gonum.org/v1/gonum/graph"
	"gonum.org/v1/gonum/graph/simple"
	"gonum.org/v1/gonum/graph/topo"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/toposort"
)

// Order returns one valid execution order (prerequisites first).
func Order(g toposort.Graph) ([]string, error) {
	dg := simple.NewDirectedGraph()
	ids := map[string]int64{}
	names := map[int64]string{}
	id := func(n string) simple.Node {
		if v, ok := ids[n]; ok {
			return simple.Node(v)
		}
		v := int64(len(ids))
		ids[n], names[v] = v, n
		dg.AddNode(simple.Node(v))
		return simple.Node(v)
	}
	keys := make([]string, 0, len(g))
	for k := range g {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, n := range keys {
		to := id(n)
		for _, d := range g[n] {
			dg.SetEdge(dg.NewEdge(id(d), to)) // edge prerequisite -> dependent
		}
	}
	byName := func(ns []graph.Node) {
		sort.Slice(ns, func(i, j int) bool { return names[ns[i].ID()] < names[ns[j].ID()] })
	}
	sorted, err := topo.SortStabilized(dg, byName)
	var u topo.Unorderable
	if errors.As(err, &u) {
		return nil, &toposort.CycleError{}
	}
	out := make([]string, len(sorted))
	for i, n := range sorted {
		out[i] = names[n.ID()]
	}
	return out, err
}
