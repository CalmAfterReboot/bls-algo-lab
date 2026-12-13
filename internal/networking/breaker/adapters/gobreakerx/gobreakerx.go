// Package gobreakerx adapts github.com/sony/gobreaker/v2 to breaker.Executor.
//
// Verified against gobreaker v2.4.0 source: gobreaker.go
// NewCircuitBreaker[T any](st Settings) *CircuitBreaker[T],
// (*CircuitBreaker[T]).Execute(req func() (T, error)) (T, error); Settings has
// Name, MaxRequests, Interval, BucketPeriod, Timeout, ReadyToTrip,
// OnStateChange, IsSuccessful, IsExcluded; counter.go Counts has
// ConsecutiveFailures uint32. IsExcluded keeps client errors out of the counts.
// v2/gobreaker.go:24 ErrTooManyRequests and :26 ErrOpenState are mapped to
// breaker.ErrOpen so callers handle both implementations the same way.
package gobreakerx

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sony/gobreaker/v2"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/breaker"
)

// Breaker wraps a gobreaker circuit breaker.
type Breaker struct {
	cb *gobreaker.CircuitBreaker[struct{}]
}

// New builds a breaker that opens after failures consecutive failures and
// probes again after openFor. excluded errors (for example HTTP 4xx) are
// neither successes nor failures.
func New(name string, failures uint32, openFor time.Duration, excluded func(error) bool) *Breaker {
	st := gobreaker.Settings{
		Name:        name,
		MaxRequests: 1,
		Timeout:     openFor,
		ReadyToTrip: func(c gobreaker.Counts) bool { return c.ConsecutiveFailures >= failures },
		IsExcluded:  excluded,
	}
	return &Breaker{cb: gobreaker.NewCircuitBreaker[struct{}](st)}
}

// Do implements breaker.Executor.
func (b *Breaker) Do(ctx context.Context, fn func(context.Context) error) error {
	_, err := b.cb.Execute(func() (struct{}, error) { return struct{}{}, fn(ctx) })
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return fmt.Errorf("%w (%v)", breaker.ErrOpen, err)
	}
	return err
}
