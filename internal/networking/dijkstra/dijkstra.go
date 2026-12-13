// Package dijkstra computes lowest-cost paths in graphs with non-negative
// edge weights (latency, link cost, detection risk).
//
// It pops the closest unsettled node from a binary min-heap, settles it, and
// relaxes its outgoing edges; once settled, a node's distance is final. That
// greedy invariant breaks with negative weights, so ShortestPath rejects them
// instead of silently returning a wrong route (use Bellman-Ford there).
// adapters/gonumpath runs the same query through gonum.org/v1/gonum.
package dijkstra

import (
	"container/heap"
	"context"
	"fmt"
	"math"
	"slices"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrNegativeWeight is returned when a negative edge is reachable.
	ErrNegativeWeight = Error("dijkstra: negative edge weight")
	// ErrUnreachable is returned when dst cannot be reached from src.
	ErrUnreachable = Error("dijkstra: destination unreachable")
)

// Edge is a weighted, directed edge.
type Edge struct {
	To     string
	Weight float64
}

// Graph is the port: anything that lists a node's outgoing edges.
type Graph interface {
	Neighbours(node string) []Edge
}

// MapGraph is an adjacency-list Graph.
type MapGraph map[string][]Edge

// Neighbours implements Graph.
func (g MapGraph) Neighbours(n string) []Edge { return g[n] }

type item struct {
	node string
	dist float64
}

type minHeap []item

func (h minHeap) Len() int           { return len(h) }
func (h minHeap) Less(i, j int) bool { return h[i].dist < h[j].dist }
func (h minHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)        { *h = append(*h, x.(item)) }
func (h *minHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// ShortestPath returns the node sequence and total cost from src to dst.
// It checks ctx every 1024 settled nodes so huge graphs stay cancellable.
func ShortestPath(ctx context.Context, g Graph, src, dst string) ([]string, float64, error) {
	dist := map[string]float64{src: 0}
	prev := map[string]string{}
	settled := map[string]bool{}
	h := &minHeap{{node: src}}
	for pops := 0; h.Len() > 0; pops++ {
		if pops%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
		}
		cur := heap.Pop(h).(item)
		if settled[cur.node] {
			continue // stale heap entry (lazy deletion)
		}
		settled[cur.node] = true
		if cur.node == dst {
			break
		}
		for _, e := range g.Neighbours(cur.node) {
			if e.Weight < 0 {
				return nil, 0, fmt.Errorf("%w: %s->%s = %v", ErrNegativeWeight, cur.node, e.To, e.Weight)
			}
			nd := cur.dist + e.Weight
			if old, ok := dist[e.To]; !ok || nd < old {
				dist[e.To], prev[e.To] = nd, cur.node
				heap.Push(h, item{node: e.To, dist: nd})
			}
		}
	}
	d, ok := dist[dst]
	if !ok || math.IsInf(d, 1) {
		return nil, 0, ErrUnreachable
	}
	path := []string{dst}
	for n := dst; n != src; {
		n = prev[n]
		path = append(path, n)
	}
	slices.Reverse(path)
	return path, d, nil
}
