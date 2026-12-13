// Package scc finds strongly connected components with Tarjan's algorithm.
//
// In an IAM graph an SCC is a privilege cluster: every member can reach every
// other, so compromising one compromises all, and revoking one edge inside
// the cluster rarely helps. Tarjan assigns each node a DFS index and a
// "low-link" (the smallest index reachable through its subtree plus one back
// edge); when low == index the node roots a component, which is popped off
// the stack. One DFS, O(V+E). This version is iterative (explicit call stack)
// so deep graphs cannot overflow. adapters/gonumtopo calls
// gonum.org/v1/gonum/graph/topo.TarjanSCC.
package scc

import "sort"

// Graph is a directed graph that can enumerate its nodes.
type Graph interface {
	Nodes() []string
	Neighbours(node string) []string
}

// MapGraph is an adjacency-list Graph with deterministic node order.
type MapGraph map[string][]string

// Nodes implements Graph.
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

// Tarjan returns all SCCs in reverse topological order.
func Tarjan(g Graph) [][]string {
	index, low := map[string]int{}, map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var out [][]string
	next := 0
	type frame struct {
		v    string
		i    int
		nbrs []string
	}
	visit := func(v string) frame {
		index[v], low[v] = next, next
		next++
		stack = append(stack, v)
		onStack[v] = true
		return frame{v: v, nbrs: g.Neighbours(v)}
	}
	for _, root := range g.Nodes() {
		if _, seen := index[root]; seen {
			continue
		}
		call := []frame{visit(root)}
		for len(call) > 0 {
			f := &call[len(call)-1]
			if f.i < len(f.nbrs) {
				w := f.nbrs[f.i]
				f.i++
				if _, seen := index[w]; !seen {
					call = append(call, visit(w))
				} else if onStack[w] {
					low[f.v] = min(low[f.v], index[w])
				}
				continue
			}
			v := f.v
			if low[v] == index[v] {
				var comp []string
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					comp = append(comp, w)
					if w == v {
						break
					}
				}
				sort.Strings(comp)
				out = append(out, comp)
			}
			call = call[:len(call)-1]
			if len(call) > 0 {
				p := call[len(call)-1].v
				low[p] = min(low[p], low[v])
			}
		}
	}
	return out
}

// Clusters returns only components with more than one member.
func Clusters(g Graph) [][]string {
	var out [][]string
	for _, c := range Tarjan(g) {
		if len(c) > 1 {
			out = append(out, c)
		}
	}
	return out
}
