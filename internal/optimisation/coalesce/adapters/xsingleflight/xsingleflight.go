// Package xsingleflight wraps golang.org/x/sync/singleflight with
// per-caller context cancellation via DoChan.
//
// Verified against golang.org/x/sync v0.25.0 source: singleflight.go:91
// Do(key string, fn func() (any, error)) (v any, err error, shared bool),
// :121 DoChan(key string, fn func() (any, error)) <-chan Result,
// :210 Forget(key string). The fetch itself does not receive a context, so
// give it its own timeout.
package xsingleflight

import (
	"context"

	"golang.org/x/sync/singleflight"
)

// Group wraps a singleflight.Group.
type Group struct{ g singleflight.Group }

// New returns an empty group.
func New() *Group { return &Group{} }

// Do coalesces fn by key and lets the caller abandon the wait.
func (g *Group) Do(ctx context.Context, key string, fn func() (any, error)) (any, bool, error) {
	select {
	case r := <-g.g.DoChan(key, fn):
		return r.Val, r.Shared, r.Err
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
}
