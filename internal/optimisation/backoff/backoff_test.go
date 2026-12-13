package backoff_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/backoff"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
)

type noSleep struct{ slept []time.Duration }

func (n *noSleep) Sleep(ctx context.Context, d time.Duration) error {
	n.slept = append(n.slept, d)
	return ctx.Err()
}

func TestFullJitterBoundsAndSpread(t *testing.T) {
	r := backoff.New(backoff.Policy{Base: time.Second, Cap: 30 * time.Second, MaxAttempts: 10}, randx.NewDeterministic(1), &noSleep{})
	for attempt := range 10 {
		ceiling := min(30*time.Second, time.Second<<attempt)
		for range 200 {
			if d := r.Delay(attempt, 0); d < 0 || d > ceiling {
				t.Fatalf("attempt %d delay %v outside [0,%v]", attempt, d, ceiling)
			}
		}
	}
	// Herd: 1,000 clients retry once after an outage; count retries per 100 ms.
	peak := func(j backoff.Jitter) int {
		rr := backoff.New(backoff.Policy{Base: 2 * time.Second, Cap: time.Minute, MaxAttempts: 2, Jitter: j}, randx.NewDeterministic(2), &noSleep{})
		buckets := map[int64]int{}
		m := 0
		for range 1000 {
			b := int64(rr.Delay(0, 0) / (100 * time.Millisecond))
			buckets[b]++
			m = max(m, buckets[b])
		}
		return m
	}
	if none, full := peak(backoff.None), peak(backoff.Full); none != 1000 || full > 120 {
		t.Fatalf("peak per 100ms: none=%d full=%d", none, full)
	}
}

func TestPermanentAndCancel(t *testing.T) {
	ctx := context.Background()
	s := &noSleep{}
	r := backoff.New(backoff.Policy{Base: time.Millisecond, Cap: time.Second, MaxAttempts: 5}, randx.NewDeterministic(3), s)
	calls := 0
	_, err := backoff.Do(ctx, r, func(context.Context) (int, error) {
		calls++
		return 0, backoff.Permanent(errors.New("401 unauthorised"))
	})
	if calls != 1 || err == nil {
		t.Fatalf("permanent error retried: calls=%d", calls)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := backoff.Do(cctx, r, func(context.Context) (int, error) { return 0, errors.New("503") }); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation must stop retries: %v", err)
	}
}

// ExampleDo calls a throttling cloud API (429/503) from a sync job.
func ExampleDo() {
	sleeper := &noSleep{} // backoff.TimerSleeper{} in production
	r := backoff.New(backoff.Policy{Base: 200 * time.Millisecond, Cap: 15 * time.Second, MaxAttempts: 5}, randx.NewSeeded(), sleeper)
	attempts := 0
	v, err := backoff.Do(context.Background(), r, func(context.Context) (string, error) {
		if attempts++; attempts < 3 {
			return "", errors.New("503 service unavailable")
		}
		return "200 OK", nil
	})
	fmt.Println(v, err, attempts, len(sleeper.slept))
	// Output: 200 OK <nil> 3 2
}
