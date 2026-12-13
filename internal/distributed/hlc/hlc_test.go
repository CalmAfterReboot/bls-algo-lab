package hlc_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/hlc"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestMonotonicWhenWallClockStepsBack(t *testing.T) {
	pt := clock.NewFake(time.Unix(100, 0))
	c := hlc.New(pt, time.Second)
	a := c.Now()
	pt.Advance(-5 * time.Second) // NTP steps the clock back
	b := c.Now()
	if b.Compare(a) != 1 || b.Wall != a.Wall || b.Logical != 1 {
		t.Fatalf("a=%v b=%v: HLC must keep moving forward", a, b)
	}
}

func TestReceiveRespectsCausality(t *testing.T) {
	ptA, ptB := clock.NewFake(time.Unix(200, 0)), clock.NewFake(time.Unix(199, 0)) // B lags by 1s
	a, b := hlc.New(ptA, 2*time.Second), hlc.New(ptB, 2*time.Second)
	sent := a.Now()
	recv, err := b.Update(sent)
	if err != nil || recv.Compare(sent) != 1 {
		t.Fatalf("receive %v must be after send %v (%v)", recv, sent, err)
	}
	if _, err := b.Update(hlc.Timestamp{Wall: time.Unix(500, 0).UnixNano()}); !errors.Is(err, hlc.ErrClockOffset) {
		t.Fatal("wildly future timestamp must be rejected")
	}
}

func TestVectorClocks(t *testing.T) {
	a, b := hlc.VectorClock{}, hlc.VectorClock{}
	a.Tick("a")
	b.Tick("b")
	if a.Compare(b) != hlc.Concurrent {
		t.Fatal("independent events are concurrent")
	}
	b.Merge(a)
	b.Tick("b")
	if a.Compare(b) != hlc.Before {
		t.Fatal("a happened before b after merge")
	}
}

// ExampleClock orders audit events from two endpoints with skewed clocks.
func ExampleClock() {
	laptop := hlc.New(clock.NewFake(time.Unix(1_000, 0)), 5*time.Second)
	server := hlc.New(clock.NewFake(time.Unix(998, 0)), 5*time.Second) // 2s behind
	login := laptop.Now()
	recorded, _ := server.Update(login) // server receives the login event
	fmt.Println(recorded.Compare(login) > 0)
	// Output: true
}
