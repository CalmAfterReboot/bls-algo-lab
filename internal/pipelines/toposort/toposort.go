// Package toposort orders a dependency DAG (CI stages, Terraform resources,
// build targets) with Kahn's algorithm and runs it in parallel waves.
//
// Count each node's unfinished prerequisites; every node at zero is ready.
// Emit all ready nodes as one wave (they can run in parallel), decrement their
// dependents, repeat. If nodes remain but none is ready, they form a cycle:
// fail fast and name them, rather than hanging the orchestrator or deploying
// an app before its network exists. Waves are sorted so plans are
// deterministic (Go map order is random). adapters/gonumtopo uses gonum's
// topo.SortStabilized.
package toposort

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// CycleError lists the nodes that could not be ordered.
type CycleError struct{ Remaining []string }

func (e *CycleError) Error() string {
	return "toposort: dependency cycle among " + strings.Join(e.Remaining, ", ")
}

// Graph maps each node to its prerequisites.
type Graph map[string][]string

// Waves returns nodes grouped into parallel execution waves.
func Waves(g Graph) ([][]string, error) {
	indeg := map[string]int{}
	dependents := map[string][]string{}
	for n, deps := range g {
		if _, ok := indeg[n]; !ok {
			indeg[n] = 0
		}
		for _, d := range deps {
			if _, ok := indeg[d]; !ok {
				indeg[d] = 0
			}
			indeg[n]++
			dependents[d] = append(dependents[d], n)
		}
	}
	var ready []string
	for n, c := range indeg {
		if c == 0 {
			ready = append(ready, n)
		}
	}
	var waves [][]string
	done := 0
	for len(ready) > 0 {
		sort.Strings(ready)
		waves = append(waves, ready)
		done += len(ready)
		var next []string
		for _, n := range ready {
			for _, m := range dependents[n] {
				if indeg[m]--; indeg[m] == 0 {
					next = append(next, m)
				}
			}
		}
		ready = next
	}
	if done != len(indeg) {
		var rem []string
		for n, c := range indeg {
			if c > 0 {
				rem = append(rem, n)
			}
		}
		sort.Strings(rem)
		return nil, &CycleError{Remaining: rem}
	}
	return waves, nil
}

// Runner executes a DAG wave by wave with bounded parallelism.
type Runner struct{ MaxParallel int }

// Run calls step for every node. The first failure cancels the rest of the
// current wave and stops later waves.
func (r Runner) Run(ctx context.Context, g Graph, step func(ctx context.Context, node string) error) error {
	waves, err := Waves(g)
	if err != nil {
		return err
	}
	limit := max(r.MaxParallel, 1)
	for i, wave := range waves {
		wctx, cancel := context.WithCancel(ctx)
		sem := make(chan struct{}, limit)
		var wg sync.WaitGroup
		var once sync.Once
		var first error
		for _, n := range wave {
			if wctx.Err() != nil {
				break
			}
			sem <- struct{}{}
			wg.Add(1)
			go func() {
				defer func() { <-sem; wg.Done() }()
				if err := step(wctx, n); err != nil {
					once.Do(func() { first = fmt.Errorf("toposort: wave %d step %s: %w", i+1, n, err); cancel() })
				}
			}()
		}
		wg.Wait()
		cancel()
		if first != nil {
			return first
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}
