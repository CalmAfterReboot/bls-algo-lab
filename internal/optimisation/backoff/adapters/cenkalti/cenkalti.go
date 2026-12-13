// Package cenkalti retries with github.com/cenkalti/backoff/v7.
//
// Verified against cenkalti/backoff v7.0.3 source (module path
// github.com/cenkalti/backoff/v7): retry.go:114
// Retry[T any](ctx context.Context, operation Operation[T], opts ...RetryOption) (T, error),
// :15 type Operation[T any] func() (T, error), :41 WithBackOff, :65
// WithMaxTries(n uint); exponential.go:66 NewExponentialBackOff() with fields
// InitialInterval, RandomizationFactor, Multiplier, MaxInterval; error.go:85
// Permanent(err error) error. Its jitter is ±RandomizationFactor around the
// interval, not AWS full jitter; prefer the in-repo Retrier when herd
// behaviour matters. v4 (the draft) and v5 have different APIs.
package cenkalti

import (
	"context"
	"time"

	"github.com/cenkalti/backoff/v7"
)

// Retry runs op with exponential backoff and at most tries attempts.
func Retry[T any](ctx context.Context, tries uint, op func() (T, error)) (T, error) {
	b := backoff.NewExponentialBackOff()
	b.InitialInterval = 200 * time.Millisecond
	b.MaxInterval = 15 * time.Second
	b.RandomizationFactor = 0.5
	return backoff.Retry(ctx, backoff.Operation[T](op), backoff.WithBackOff(b), backoff.WithMaxTries(tries))
}
