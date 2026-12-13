// Package boundedpar runs many tasks concurrently with a hard concurrency
// limit and first-error cancellation (the semantics of
// golang.org/x/sync/errgroup with SetLimit).
//
// Goroutines are cheap because the Go scheduler multiplexes them onto OS
// threads: each processor (P) has a local run queue, and an idle P steals
// half of another P's queue (work stealing), so there is no global lock on
// the hot path. What is not cheap is what the tasks touch: 50,000 parallel
// SSH or HTTPS sessions exhaust file descriptors, ephemeral ports and the
// patience of the devices on the other end. Group caps concurrency with a
// semaphore channel. Go blocks while the limit is reached, and the first
// error cancels the shared context so the remaining tasks can stop early.
// adapters/xerrgroup is the same thing via golang.org/x/sync/errgroup.
package boundedpar

import (
	"context"
	"sync"
)

// Group runs tasks with bounded concurrency.
type Group struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	sem    chan struct{}
	wg     sync.WaitGroup
	once   sync.Once
	err    error
}

// WithContext returns a group limited to limit concurrent tasks and a context
// cancelled on the first error.
func WithContext(ctx context.Context, limit int) (*Group, context.Context) {
	ctx, cancel := context.WithCancelCause(ctx)
	return &Group{ctx: ctx, cancel: cancel, sem: make(chan struct{}, max(limit, 1))}, ctx
}

// Go starts f, blocking while limit tasks are running. If the group's
// context is already done, f is not started.
func (g *Group) Go(f func(ctx context.Context) error) {
	select {
	case g.sem <- struct{}{}:
	case <-g.ctx.Done():
		return
	}
	g.wg.Add(1)
	go func() {
		defer func() { <-g.sem; g.wg.Done() }()
		if err := f(g.ctx); err != nil {
			g.once.Do(func() { g.err = err; g.cancel(err) })
		}
	}()
}

// Wait blocks until all started tasks finish and returns the first error.
func (g *Group) Wait() error {
	g.wg.Wait()
	g.cancel(nil)
	return g.err
}
