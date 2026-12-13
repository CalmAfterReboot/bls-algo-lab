package slidingwindow_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/slidingwindow"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestBoundaryBurstIsBlocked(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFake(time.Date(2026, 1, 1, 12, 0, 59, 0, time.UTC))
	c, err := slidingwindow.New(slidingwindow.Config{Limit: 10, Window: time.Minute, MaxKeys: 10}, clk)
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if ok, _ := c.Allow(ctx, "k"); !ok {
			t.Fatal("first 10 at 12:00:59 should pass")
		}
	}
	clk.Advance(2 * time.Second) // 12:01:01: a fixed window would allow 10 more
	passed := 0
	for range 10 {
		if ok, _ := c.Allow(ctx, "k"); ok {
			passed++
		}
	}
	// weight = 1 - 1/60, estimate = 10*0.983 = 9.83 -> only 1 more fits.
	if passed != 1 {
		t.Fatalf("sliding counter allowed %d, want 1", passed)
	}
}

func TestFullIdleWindowResets(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFake(time.Unix(0, 0))
	c, _ := slidingwindow.New(slidingwindow.Config{Limit: 1, Window: time.Second, MaxKeys: 1}, clk)
	c.Allow(ctx, "a")
	if ok, _ := c.Allow(ctx, "b"); ok {
		t.Fatal("key cap must fail closed")
	}
	clk.Advance(3 * time.Second)
	if ok, _ := c.Allow(ctx, "b"); !ok {
		t.Fatal("stale key should be evicted")
	}
}

// ExampleCounter shows brute-force login throttling: 5 failures per
// rolling minute per username.
func ExampleCounter() {
	ctx := context.Background()
	clk := clock.NewFake(time.Date(2026, 1, 1, 9, 0, 30, 0, time.UTC))
	var limiter slidingwindow.KeyedLimiter // or redislog.New(...) across replicas
	limiter, _ = slidingwindow.New(slidingwindow.Config{Limit: 5, Window: time.Minute, MaxKeys: 100_000}, clk)

	for attempt := 1; attempt <= 6; attempt++ {
		ok, _ := limiter.Allow(ctx, "login:alice")
		fmt.Println(attempt, ok)
	}
	// Output:
	// 1 true
	// 2 true
	// 3 true
	// 4 true
	// 5 true
	// 6 false
}
