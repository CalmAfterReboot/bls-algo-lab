// Package coalesce collapses identical concurrent requests into one backend
// call (the "singleflight" pattern).
//
// When a hot cache key (a JWKS document, a DNS answer, a config blob)
// expires, a thousand goroutines miss at once and a thousand identical
// requests hit the origin: a cache stampede. Group lets the first caller for a
// key run the fetch while the others wait for its result. Three refinements
// over the classic x/sync/singleflight Do:
//   - each waiter honours its own context and can give up, but the shared fetch
//     runs on a context detached from any single caller (context.WithoutCancel)
//     with its own timeout, so one impatient client cannot fail everyone;
//   - a panic in the fetch becomes an error for every waiter instead of
//     crashing them all;
//   - results are shared, so V should be immutable (or copied by the caller).
//
// adapters/xsingleflight uses golang.org/x/sync/singleflight.DoChan.
package coalesce

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// PanicError carries a recovered panic from the shared fetch.
type PanicError struct{ Value any }

func (p *PanicError) Error() string { return fmt.Sprintf("coalesce: fetch panicked: %v", p.Value) }

type call[V any] struct {
	done chan struct{}
	val  V
	err  error
	dups int
}

// Group coalesces calls by key.
type Group[K comparable, V any] struct {
	mu      sync.Mutex
	calls   map[K]*call[V]
	timeout time.Duration
}

// New returns a group whose shared fetches time out after timeout.
func New[K comparable, V any](timeout time.Duration) *Group[K, V] {
	return &Group[K, V]{calls: map[K]*call[V]{}, timeout: timeout}
}

// Do returns fn's result for key, running fn at most once per key at a time.
// shared reports whether the result was produced for another caller too.
func (g *Group[K, V]) Do(ctx context.Context, key K, fn func(context.Context) (V, error)) (v V, shared bool, err error) {
	g.mu.Lock()
	c, ok := g.calls[key]
	if ok {
		c.dups++
	} else {
		c = &call[V]{done: make(chan struct{})}
		g.calls[key] = c
		go g.run(ctx, key, c, fn)
	}
	g.mu.Unlock()
	select {
	case <-c.done:
		g.mu.Lock()
		shared = c.dups > 0
		g.mu.Unlock()
		return c.val, shared, c.err
	case <-ctx.Done():
		var zero V
		return zero, ok, ctx.Err()
	}
}

func (g *Group[K, V]) run(parent context.Context, key K, c *call[V], fn func(context.Context) (V, error)) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), g.timeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			c.err = &PanicError{Value: r}
		}
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(c.done)
	}()
	c.val, c.err = fn(ctx)
}
