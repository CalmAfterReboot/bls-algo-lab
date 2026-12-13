package pqueue_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/pqueue"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func epoch() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

// starve pushes one low-priority job, then one high-priority job per second,
// popping one per round. It returns the round the low job ran (0 = never).
func starve(step time.Duration) int {
	clk := clock.NewFake(epoch())
	q := pqueue.New[string](clk, pqueue.Options{AgingStep: step})
	_ = q.Push("backup", 1)
	for round := 1; round <= 10; round++ {
		clk.Advance(time.Second)
		_ = q.Push(fmt.Sprintf("interactive-%d", round), 5)
		if it, _ := q.Pop(); it.Value == "backup" {
			return round
		}
	}
	return 0
}

func TestAgingPreventsStarvation(t *testing.T) {
	if got := starve(0); got != 0 {
		t.Fatalf("without aging backup ran in round %d", got)
	}
	// effective(backup) = 1 + round; ties with 5 at round 4, FIFO wins.
	if got := starve(time.Second); got != 4 {
		t.Fatalf("with aging backup ran in round %d, want 4", got)
	}
}

func TestOrderingAndBounds(t *testing.T) {
	q := pqueue.New[int](clock.NewFake(epoch()), pqueue.Options{MaxLen: 3})
	for _, p := range []int{2, 9, 2} {
		if err := q.Push(p, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.Push(1, 1); !errors.Is(err, pqueue.ErrFull) {
		t.Fatalf("got %v", err)
	}
	if err := pqueue.New[int](clock.NewFake(epoch()), pqueue.Options{}).Push(0, pqueue.MaxPriority+1); !errors.Is(err, pqueue.ErrPriority) {
		t.Fatalf("got %v", err)
	}
	var got []int
	for q.Len() > 0 {
		it, _ := q.Pop()
		got = append(got, it.Value)
	}
	if fmt.Sprint(got) != "[9 2 2]" {
		t.Fatalf("got %v", got)
	}
}

func TestPopWait(t *testing.T) {
	q := pqueue.New[string](clock.NewFake(epoch()), pqueue.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := q.PopWait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	go func() { time.Sleep(5 * time.Millisecond); _ = q.Push("job", 1) }()
	it, err := q.PopWait(context.Background())
	if err != nil || it.Value != "job" {
		t.Fatalf("got %v %v", it, err)
	}
}

// ExampleQueue is a provisioning worker: tickets outrank nightly jobs, but a
// nightly job waiting long enough still gets a turn.
func ExampleQueue() {
	clk := clock.NewFake(epoch())
	q := pqueue.New[string](clk, pqueue.Options{AgingStep: time.Minute, MaxLen: 1000})
	_ = q.Push("nightly: rotate logs", 1)
	clk.Advance(10 * time.Minute)
	_ = q.Push("ticket: reset MFA", 8)
	it, _ := q.Pop()
	fmt.Println(it.Value, q.Effective(it))
	// Output: nightly: rotate logs 11
}
