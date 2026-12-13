package leakybucket_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/leakybucket"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

// recordingSleeper advances the fake clock instead of sleeping.
type recordingSleeper struct {
	clk   *clock.Fake
	waits []time.Duration
}

func (r *recordingSleeper) Sleep(ctx context.Context, d time.Duration) error {
	r.waits = append(r.waits, d)
	r.clk.Advance(d)
	return ctx.Err()
}

func TestConstantSpacing(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	s := &recordingSleeper{clk: clk}
	b, err := leakybucket.New(leakybucket.Config{Rate: 50, Per: time.Second, MaxQueueDelay: time.Second}, clk, s)
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := b.Take(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	// First call is immediate; then exactly 20ms between calls.
	for _, w := range s.waits {
		if w != 20*time.Millisecond {
			t.Fatalf("waits = %v, want 20ms each", s.waits)
		}
	}
}

func TestQueueBoundAndCancellation(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	b, _ := leakybucket.New(leakybucket.Config{Rate: 1, Per: time.Second, MaxQueueDelay: 1500 * time.Millisecond}, clk, leakybucket.TimerSleeper{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = b.Take(ctx)    // slot 0 (no wait)
	err := b.Take(ctx) // slot 1 would wait 1s: cancelled
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	_ = b.Take(ctx) // slot 2 would wait 2s > 1.5s
	if err := b.Take(context.Background()); !errors.Is(err, leakybucket.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull, got %v", err)
	}
}

// ExampleBucket paces a bulk directory sync so the upstream never sees a burst.
func ExampleBucket() {
	clk := clock.NewFake(time.Unix(0, 0))
	pacer, _ := leakybucket.New(leakybucket.Config{Rate: 4, Per: time.Second, MaxQueueDelay: 30 * time.Second},
		clk, &recordingSleeper{clk: clk}) // production: clock.System{}, leakybucket.TimerSleeper{}

	syncUsers := func(ctx context.Context, p leakybucket.Pacer, users []string) error {
		for _, u := range users {
			if err := p.Take(ctx); err != nil {
				return fmt.Errorf("pacing %s: %w", u, err)
			}
			fmt.Printf("%v sync %s\n", clk.Now().Sub(time.Unix(0, 0)), u)
		}
		return nil
	}
	_ = syncUsers(context.Background(), pacer, []string{"alice", "bob", "carol"})
	// Output:
	// 0s sync alice
	// 250ms sync bob
	// 500ms sync carol
}
