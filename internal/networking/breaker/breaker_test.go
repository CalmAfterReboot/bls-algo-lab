package breaker_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/breaker"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestStateMachine(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFake(time.Unix(0, 0))
	b, err := breaker.New(breaker.Config{FailureThreshold: 3, OpenTimeout: 30 * time.Second, HalfOpenProbes: 2}, clk)
	if err != nil {
		t.Fatal(err)
	}
	fail := func(context.Context) error { return errors.New("timeout") }
	ok := func(context.Context) error { return nil }
	for range 3 {
		_ = b.Do(ctx, fail)
	}
	if b.State() != breaker.Open {
		t.Fatalf("want open, got %v", b.State())
	}
	called := false
	if err := b.Do(ctx, func(context.Context) error { called = true; return nil }); !errors.Is(err, breaker.ErrOpen) || called {
		t.Fatal("open breaker must fail fast without calling fn")
	}
	clk.Advance(30 * time.Second)
	if b.State() != breaker.HalfOpen {
		t.Fatalf("want half-open, got %v", b.State())
	}
	_ = b.Do(ctx, ok)
	_ = b.Do(ctx, ok)
	if b.State() != breaker.Closed {
		t.Fatalf("two good probes should close, got %v", b.State())
	}
}

type httpError struct{ code int }

func (e httpError) Error() string { return fmt.Sprintf("http %d", e.code) }

func TestClientErrorsDoNotTrip(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	b, _ := breaker.New(breaker.Config{
		FailureThreshold: 2, OpenTimeout: time.Minute, HalfOpenProbes: 1,
		IsFailure: func(err error) bool {
			var he httpError
			if errors.As(err, &he) {
				return he.code >= 500
			}
			return err != nil
		},
	}, clk)
	for range 10 {
		_ = b.Do(context.Background(), func(context.Context) error { return httpError{404} })
	}
	if b.State() != breaker.Closed {
		t.Fatal("404s from one user must not open the breaker for everyone")
	}
}

// ExampleBreaker guards a slow identity-provider lookup and serves cached data
// while the circuit is open.
func ExampleBreaker() {
	clk := clock.NewFake(time.Unix(0, 0))
	var exec breaker.Executor // or gobreakerx.New(...)
	exec, _ = breaker.New(breaker.Config{FailureThreshold: 2, OpenTimeout: 10 * time.Second, HalfOpenProbes: 1,
		OnStateChange: func(from, to breaker.State) { fmt.Println("state:", from, "->", to) }}, clk)

	lookup := func(ctx context.Context, user string) string {
		var group string
		err := exec.Do(ctx, func(context.Context) error { return errors.New("idp timeout") })
		if err != nil {
			group = "cached:staff" // degrade gracefully
		}
		return group
	}
	for range 3 {
		fmt.Println(lookup(context.Background(), "alice"))
	}
	// Output:
	// cached:staff
	// state: closed -> open
	// cached:staff
	// cached:staff
}
