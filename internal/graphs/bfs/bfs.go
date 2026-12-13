// Package bfs finds shortest (fewest-hop) paths and blast radius in identity
// and network graphs: "Helpdesk -> ... -> GlobalAdmin" attack paths,
// lateral-movement hop counts and everything within N hops of a compromised
// account.
//
// Breadth-first search expands the frontier one level at a time, so the
// first time it reaches a node it has used the fewest edges. A visited set is
// mandatory: nested groups and role assumptions are often circular, and
// without it BFS loops until memory runs out. Limits bound work on graphs
// built from untrusted directory data.
package bfs

import (
	"context"
	"slices"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrNoPath means dst is unreachable within the limits.
	ErrNoPath = Error("bfs: no path")
	// ErrBudget means MaxVisited was exceeded.
	ErrBudget = Error("bfs: visit budget exceeded")
)

// Graph lists outgoing edges ("member of", "can assume", "owns").
type Graph interface {
	Neighbours(node string) []string
}

// MapGraph is an adjacency-list Graph.
type MapGraph map[string][]string

// Neighbours implements Graph.
func (g MapGraph) Neighbours(n string) []string { return g[n] }

// Limits bound a search. Zero means unlimited.
type Limits struct {
	MaxDepth   int
	MaxVisited int
}

// ShortestPath returns the fewest-hop path from src to dst.
func ShortestPath(ctx context.Context, g Graph, src, dst string, lim Limits) ([]string, error) {
	parent := map[string]string{src: src}
	depth := map[string]int{src: 0}
	queue := []string{src}
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cur := queue[0]
		queue = queue[1:]
		if cur == dst {
			path := []string{dst}
			for n := dst; n != src; n = parent[n] {
				path = append(path, parent[n])
			}
			slices.Reverse(path)
			return path, nil
		}
		if lim.MaxDepth > 0 && depth[cur] >= lim.MaxDepth {
			continue
		}
		for _, nx := range g.Neighbours(cur) {
			if _, seen := parent[nx]; seen {
				continue
			}
			if lim.MaxVisited > 0 && len(parent) >= lim.MaxVisited {
				return nil, ErrBudget
			}
			parent[nx], depth[nx] = cur, depth[cur]+1
			queue = append(queue, nx)
		}
	}
	return nil, ErrNoPath
}

// BlastRadius returns every node reachable within hops, with its distance.
func BlastRadius(ctx context.Context, g Graph, src string, hops int, lim Limits) (map[string]int, error) {
	dist := map[string]int{src: 0}
	frontier := []string{src}
	for d := 1; d <= hops && len(frontier) > 0; d++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var next []string
		for _, n := range frontier {
			for _, nx := range g.Neighbours(n) {
				if _, seen := dist[nx]; seen {
					continue
				}
				if lim.MaxVisited > 0 && len(dist) >= lim.MaxVisited {
					return dist, ErrBudget
				}
				dist[nx] = d
				next = append(next, nx)
			}
		}
		frontier = next
	}
	return dist, nil
}
