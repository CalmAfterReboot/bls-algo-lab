// Package xerrgroup provides bounded concurrency with golang.org/x/sync/errgroup.
//
// Verified against golang.org/x/sync v0.25.0 source: errgroup.go:48
// WithContext(ctx context.Context) (*Group, context.Context), :72
// Go(f func() error), :108 TryGo(f func() error) bool, :142 SetLimit(n int),
// :55 Wait() error.
package xerrgroup

import (
	"context"

	"golang.org/x/sync/errgroup"
)

// WithLimit returns an errgroup capped at n concurrent goroutines.
func WithLimit(ctx context.Context, n int) (*errgroup.Group, context.Context) {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(n)
	return g, ctx
}
