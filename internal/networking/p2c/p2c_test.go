package p2c_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/p2c"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
)

func TestPrefersLessLoaded(t *testing.T) {
	p, err := p2c.New([]string{"a", "b"}, randx.NewDeterministic(1), clock.System{}, p2c.Config{ConsecutiveFailures: 3, EjectFor: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	busy, _, _ := p.Acquire() // one in flight on some backend
	for range 20 {
		b, release, err := p.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		if b == busy {
			t.Fatal("with two backends P2C must pick the idle one")
		}
		release(nil)
	}
}

func TestBlackHoleIsEjected(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	p, _ := p2c.New([]string{"bad", "good"}, randx.NewDeterministic(7), clk, p2c.Config{ConsecutiveFailures: 2, EjectFor: 30 * time.Second})
	boom := errors.New("500")
	for range 50 {
		b, release, err := p.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		if b.Value == "bad" {
			release(boom) // fails instantly, so in-flight is always 0
		} else {
			release(nil)
		}
	}
	for range 20 {
		b, release, _ := p.Acquire()
		if b.Value == "bad" {
			t.Fatal("black-hole backend should be ejected")
		}
		release(nil)
	}
	clk.Advance(31 * time.Second)
	seenBad := false
	for range 50 {
		b, release, _ := p.Acquire()
		seenBad = seenBad || b.Value == "bad"
		release(nil)
	}
	if !seenBad {
		t.Fatal("ejected backend should return after EjectFor")
	}
}

// ExamplePicker shows a gRPC/HTTP client wrapping each call with Acquire/release.
func ExamplePicker() {
	pods := []string{"10.1.0.4:9000", "10.1.0.5:9000", "10.1.0.6:9000"}
	lb, _ := p2c.New(pods, randx.NewSeeded(), clock.System{}, p2c.Config{ConsecutiveFailures: 5, EjectFor: 10 * time.Second})

	call := func(send func(addr string) error) error {
		b, release, err := lb.Acquire()
		if err != nil {
			return err
		}
		err = send(b.Value)
		release(err)
		return err
	}
	err := call(func(addr string) error { return nil })
	fmt.Println(err)
	// Output: <nil>
}
