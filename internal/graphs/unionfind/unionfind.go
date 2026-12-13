// Package unionfind implements a disjoint-set forest with union by size and
// path halving, which together give O(α(n)) amortised time per operation
// (Tarjan, 1975), effectively constant.
//
// Each set is a tree; Find walks to the root, halving the path as it goes,
// and Union hangs the smaller tree under the larger root. Dropping either
// optimisation lets trees degenerate into O(n) chains (a draft bug: it
// claimed union by rank but omitted it). Use it to prove network segments are
// isolated, to merge related alerts into incidents, or to link identities.
package unionfind

import "sort"

// DSU is a growable disjoint-set structure over ints 0..n-1. Not goroutine-safe.
type DSU struct {
	parent, size []int
}

// New returns n singleton sets.
func New(n int) *DSU {
	d := &DSU{}
	for range n {
		d.Add()
	}
	return d
}

// Add creates a new singleton and returns its id.
func (d *DSU) Add() int {
	id := len(d.parent)
	d.parent = append(d.parent, id)
	d.size = append(d.size, 1)
	return id
}

// Find returns the representative of x.
func (d *DSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]] // path halving
		x = d.parent[x]
	}
	return x
}

// Union merges the sets of a and b and reports whether they were separate.
func (d *DSU) Union(a, b int) bool {
	ra, rb := d.Find(a), d.Find(b)
	if ra == rb {
		return false
	}
	if d.size[ra] < d.size[rb] {
		ra, rb = rb, ra
	}
	d.parent[rb] = ra
	d.size[ra] += d.size[rb]
	return true
}

// Connected reports whether a and b share a set.
func (d *DSU) Connected(a, b int) bool { return d.Find(a) == d.Find(b) }

// Clusterer groups string keys (alert IDs, IPs, user names).
type Clusterer struct {
	ids   map[string]int
	names []string
	dsu   *DSU
}

// NewClusterer returns an empty clusterer.
func NewClusterer() *Clusterer { return &Clusterer{ids: map[string]int{}, dsu: New(0)} }

func (c *Clusterer) id(k string) int {
	if v, ok := c.ids[k]; ok {
		return v
	}
	v := c.dsu.Add()
	c.ids[k] = v
	c.names = append(c.names, k)
	return v
}

// Link records that a and b belong together.
func (c *Clusterer) Link(a, b string) { c.dsu.Union(c.id(a), c.id(b)) }

// Same reports whether a and b are linked (directly or transitively).
func (c *Clusterer) Same(a, b string) bool {
	x, ok1 := c.ids[a]
	y, ok2 := c.ids[b]
	return ok1 && ok2 && c.dsu.Connected(x, y)
}

// Groups returns clusters, each sorted, largest first.
func (c *Clusterer) Groups() [][]string {
	by := map[int][]string{}
	for i, n := range c.names {
		r := c.dsu.Find(i)
		by[r] = append(by[r], n)
	}
	out := make([][]string, 0, len(by))
	for _, g := range by {
		sort.Strings(g)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i][0] < out[j][0]
	})
	return out
}
