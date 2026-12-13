// Package mvs implements Go's Minimal Version Selection (Russ Cox, 2018), the
// dependency-resolution algorithm behind go.mod.
//
// Each module version lists the minimum versions it requires. The build list
// is found by walking the requirement graph from the main module and keeping,
// for every module path, the highest version anywhere in the walk. No SAT
// solving, no backtracking, and the result is reproducible from go.mod alone:
// a new upstream release changes nothing until someone raises a requirement.
//
// The draft framed this entry as a "SAT/PubGrub solver" but used
// Masterminds/semver, which only compares versions and checks constraints.
// MVS is the Go-native algorithm, and semver comparison is a pluggable port
// (adapters/mastermindsemver).
package mvs

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Module is a path at a version.
type Module struct{ Path, Version string }

func (m Module) String() string { return m.Path + "@" + m.Version }

// Reqs returns the direct requirements of a module version (its go.mod).
type Reqs interface {
	Required(ctx context.Context, m Module) ([]Module, error)
}

// Comparer orders versions.
type Comparer interface {
	Compare(a, b string) int
}

// BuildList returns main followed by the selected version of every
// dependency, sorted by path.
func BuildList(ctx context.Context, main Module, reqs Reqs, cmp Comparer) ([]Module, error) {
	selected := map[string]string{}
	seen := map[Module]bool{main: true}
	queue := []Module{main}
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m := queue[0]
		queue = queue[1:]
		deps, err := reqs.Required(ctx, m)
		if err != nil {
			return nil, fmt.Errorf("mvs: %s: %w", m, err)
		}
		for _, d := range deps {
			if cur, ok := selected[d.Path]; !ok || cmp.Compare(d.Version, cur) > 0 {
				selected[d.Path] = d.Version
			}
			if !seen[d] {
				seen[d] = true
				queue = append(queue, d)
			}
		}
	}
	delete(selected, main.Path)
	out := []Module{main}
	paths := make([]string, 0, len(selected))
	for p := range selected {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		out = append(out, Module{p, selected[p]})
	}
	return out, nil
}

// SemVer compares vMAJOR.MINOR.PATCH[-pre] versions (pre-releases sort
// before their release). Use the Masterminds adapter for full SemVer 2.0.
type SemVer struct{}

// Compare implements Comparer.
func (SemVer) Compare(a, b string) int {
	pa, prea := parse(a)
	pb, preb := parse(b)
	for i := range 3 {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case prea == preb:
		return 0
	case prea == "":
		return 1
	case preb == "":
		return -1
	}
	return strings.Compare(prea, preb)
}

func parse(v string) ([3]int, string) {
	v = strings.TrimPrefix(v, "v")
	core, pre, _ := strings.Cut(v, "-")
	var out [3]int
	for i, p := range strings.SplitN(core, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out, pre
}

// MapReqs is an in-memory requirement graph.
type MapReqs map[Module][]Module

// Required implements Reqs.
func (m MapReqs) Required(_ context.Context, mod Module) ([]Module, error) { return m[mod], nil }
