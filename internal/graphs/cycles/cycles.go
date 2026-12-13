// Package cycles detects circular dependencies with a three-colour DFS:
// nested AD/Entra groups, Terraform or Helm dependencies, CNAME chains.
//
// Every node starts white (unvisited). Entering a node colours it grey (on
// the current path); finishing it colours it black. Meeting a grey node again
// means the path has looped back on itself: a cycle. The DFS here uses an
// explicit stack instead of recursion, so a maliciously deep graph cannot
// exhaust the goroutine stack.
package cycles

import "sort"

// Graph is a directed graph that can enumerate its nodes.
type Graph interface {
	Nodes() []string
	Neighbours(node string) []string
}

// MapGraph is an adjacency-list Graph with deterministic node order.
type MapGraph map[string][]string

// Nodes implements Graph (sorted, including edge-only nodes).
func (g MapGraph) Nodes() []string {
	set := map[string]bool{}
	for k, vs := range g {
		set[k] = true
		for _, v := range vs {
			set[v] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Neighbours implements Graph.
func (g MapGraph) Neighbours(n string) []string { return g[n] }

const (
	white = iota
	grey
	black
)

// Find returns one cycle as a closed path (first == last), or nil.
func Find(g Graph) []string {
	colour := map[string]int{}
	type frame struct {
		node string
		next int
	}
	for _, root := range g.Nodes() {
		if colour[root] != white {
			continue
		}
		stack := []frame{{node: root}}
		colour[root] = grey
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			nbrs := g.Neighbours(top.node)
			if top.next == len(nbrs) {
				colour[top.node] = black
				stack = stack[:len(stack)-1]
				continue
			}
			nx := nbrs[top.next]
			top.next++
			switch colour[nx] {
			case white:
				colour[nx] = grey
				stack = append(stack, frame{node: nx})
			case grey: // back edge: unwind the grey path from nx
				cycle := []string{nx}
				i := len(stack) - 1
				for ; stack[i].node != nx; i-- {
				}
				for _, f := range stack[i+1:] {
					cycle = append(cycle, f.node)
				}
				return append(cycle, nx)
			}
		}
	}
	return nil
}
