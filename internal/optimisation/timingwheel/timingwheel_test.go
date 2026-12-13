package timingwheel_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/timingwheel"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
)

func epoch() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

// TestFiresOnExactTick uses a tiny wheel (8 slots, 3 levels, horizon 512
// ticks) so that most timers cascade at least once.
func TestFiresOnExactTick(t *testing.T) {
	const tick = 10 * time.Millisecond
	start := epoch()
	w := timingwheel.New(start, timingwheel.Options{Tick: tick, Slots: 8, Levels: 3})
	r := randx.NewDeterministic(7)
	firedAt := map[int]int64{}
	want := map[int]int64{}
	now := int64(0)
	for i := range 2000 {
		// Offsets up to 500 ticks, including sub-tick ones that must round up.
		off := time.Duration(r.Int64N(int64(500 * tick)))
		exp := int64(off / tick)
		if off%tick > 0 {
			exp++
		}
		if exp == 0 {
			exp = 1
		}
		want[i] = exp
		if _, err := w.Schedule(start.Add(off), func() { firedAt[i] = now }); err != nil {
			t.Fatal(err)
		}
	}
	for now = 1; now <= 520; now++ {
		w.Advance(start.Add(time.Duration(now) * tick))
	}
	for i, exp := range want {
		if firedAt[i] != exp {
			t.Fatalf("timer %d fired at tick %d, want %d", i, firedAt[i], exp)
		}
	}
	if w.Len() != 0 {
		t.Fatalf("%d timers left", w.Len())
	}
}

func TestStopAndHorizon(t *testing.T) {
	start := epoch()
	w := timingwheel.New(start, timingwheel.Options{Tick: time.Second, Slots: 8, Levels: 2})
	if _, err := w.Schedule(start.Add(64*time.Second), func() {}); !errors.Is(err, timingwheel.ErrTooFar) {
		t.Fatalf("got %v", err)
	}
	fired := false
	id, err := w.Schedule(start.Add(30*time.Second), func() { fired = true })
	if err != nil {
		t.Fatal(err)
	}
	if !w.Stop(id) || w.Stop(id) {
		t.Fatal("Stop should succeed once")
	}
	w.Advance(start.Add(time.Minute))
	if fired {
		t.Fatal("stopped timer fired")
	}
}

// ExampleWheel expires idle VPN sessions; the service calls Advance from a
// ticker (Run) and resets a session's timer on every packet.
func ExampleWheel() {
	start := epoch()
	w := timingwheel.New(start, timingwheel.Options{Tick: time.Second}) // 256 slots x 4 levels
	expired := []string{}
	for i, idle := range []time.Duration{30 * time.Second, 5 * time.Minute, 90 * time.Second} {
		user := fmt.Sprintf("user-%d", i)
		_, _ = w.Schedule(start.Add(idle), func() { expired = append(expired, user) })
	}
	n := w.Advance(start.Add(2 * time.Minute))
	fmt.Println(n, expired, w.Len(), w.Horizon() > 365*24*time.Hour)
	// Output: 2 [user-0 user-2] 1 true
}
