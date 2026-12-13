// Package maxflow computes maximum flow and a minimum cut (Edmonds-Karp).
//
// Repeatedly find the shortest augmenting path in the residual graph with BFS
// and push the bottleneck capacity along it; O(V·E²). When no path is left,
// the nodes still reachable from the source form one side of a minimum cut
// (max-flow min-cut theorem). With unit capacities on "can reach" edges, the
// cut is the smallest set of firewall rules or IAM grants whose removal
// separates the internet from the crown jewels.
//
// The draft called a gonum "flow.EdmondsKarp" that does not exist: gonum's
// graph/flow only computes dominators. gonum v0.17.0 added
// graph/network.MaxFlowDinic, which returns the value but not the cut; see
// adapters/gonumnetwork.
package maxflow

import (
	"context"
	"sort"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrSameNode reports source == sink.
const ErrSameNode = Error("maxflow: source and sink must differ")

const eps = 1e-12

// Edge is a directed capacity.
type Edge struct {
	From, To string
	Capacity float64
}

// Network is a capacity graph. Not goroutine-safe.
type Network struct {
	cap  map[string]map[string]float64
	orig []Edge
}

// New returns an empty network.
func New() *Network { return &Network{cap: map[string]map[string]float64{}} }

// AddEdge adds capacity from -> to (parallel edges accumulate).
func (n *Network) AddEdge(from, to string, capacity float64) {
	if capacity <= 0 || from == to {
		return
	}
	for _, k := range []string{from, to} {
		if n.cap[k] == nil {
			n.cap[k] = map[string]float64{}
		}
	}
	n.cap[from][to] += capacity
	if _, ok := n.cap[to][from]; !ok {
		n.cap[to][from] = 0 // residual reverse edge
	}
	n.orig = append(n.orig, Edge{from, to, capacity})
}

// MaxFlow returns the flow value and the minimum-cut edges (sorted).
func (n *Network) MaxFlow(ctx context.Context, s, t string) (float64, []Edge, error) {
	if s == t {
		return 0, nil, ErrSameNode
	}
	res := map[string]map[string]float64{}
	for u, vs := range n.cap {
		res[u] = map[string]float64{}
		for v, c := range vs {
			res[u][v] = c
		}
	}
	flow := 0.0
	for {
		if err := ctx.Err(); err != nil {
			return 0, nil, err
		}
		parent := bfs(res, s)
		if _, ok := parent[t]; !ok {
			break
		}
		bottleneck := -1.0
		for v := t; v != s; v = parent[v] {
			if c := res[parent[v]][v]; bottleneck < 0 || c < bottleneck {
				bottleneck = c
			}
		}
		for v := t; v != s; v = parent[v] {
			u := parent[v]
			res[u][v] -= bottleneck
			res[v][u] += bottleneck
		}
		flow += bottleneck
	}
	reach := bfs(res, s)
	var cut []Edge
	for _, e := range n.orig {
		_, inS := reach[e.From]
		_, inT := reach[e.To]
		if inS && !inT {
			cut = append(cut, e)
		}
	}
	sort.Slice(cut, func(i, j int) bool { return cut[i].From+cut[i].To < cut[j].From+cut[j].To })
	return flow, cut, nil
}

func bfs(res map[string]map[string]float64, s string) map[string]string {
	parent := map[string]string{s: s}
	q := []string{s}
	for len(q) > 0 {
		u := q[0]
		q = q[1:]
		vs := make([]string, 0, len(res[u]))
		for v := range res[u] {
			vs = append(vs, v)
		}
		sort.Strings(vs) // deterministic augmenting paths
		for _, v := range vs {
			if _, seen := parent[v]; !seen && res[u][v] > eps {
				parent[v] = u
				q = append(q, v)
			}
		}
	}
	return parent
}
