// Package mst builds a minimum spanning tree with Kruskal's algorithm:
// cheapest loop-free set of links that still connects every site.
//
// Sort edges by weight, then take each edge whose endpoints are in different
// components, merging them with union-find (this package reuses
// internal/graphs/unionfind). O(E log E). An MST has zero redundancy by
// definition: losing any tree edge partitions the network. Use it for
// loop-free forwarding (what STP achieves at Layer 2) or minimum-cost
// interconnect design, then add backup links deliberately.
// adapters/gonumpath calls gonum's path.Kruskal.
package mst

import (
	"cmp"
	"slices"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/unionfind"
)

// Edge is an undirected weighted link.
type Edge struct {
	A, B   string
	Weight float64
}

// Kruskal returns the tree edges, their total weight and whether they span
// every node that appears in edges (false means the graph is disconnected and
// the result is a minimum spanning forest).
func Kruskal(edges []Edge) (tree []Edge, total float64, spans bool) {
	sorted := slices.Clone(edges)
	slices.SortStableFunc(sorted, func(x, y Edge) int {
		return cmp.Or(cmp.Compare(x.Weight, y.Weight), cmp.Compare(x.A, y.A), cmp.Compare(x.B, y.B))
	})
	c := unionfind.NewClusterer()
	nodes := map[string]bool{}
	for _, e := range sorted {
		nodes[e.A], nodes[e.B] = true, true
	}
	for _, e := range sorted {
		if e.A == e.B || c.Same(e.A, e.B) {
			continue
		}
		c.Link(e.A, e.B)
		tree = append(tree, e)
		total += e.Weight
	}
	return tree, total, len(tree) == len(nodes)-1
}
