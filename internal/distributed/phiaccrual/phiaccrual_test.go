package phiaccrual_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/phiaccrual"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestPhiGrowsWithSilence(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	d := phiaccrual.New(phiaccrual.Config{MinStdDev: 50 * time.Millisecond}, clk)
	for i := range 50 {
		d.Heartbeat()
		jitter := time.Duration(i%5) * 10 * time.Millisecond
		clk.Advance(time.Second + jitter)
	}
	d.Heartbeat()
	clk.Advance(time.Second)
	if p := d.Phi(); p > 1 {
		t.Fatalf("on-time heartbeat: phi %.2f", p)
	}
	clk.Advance(2 * time.Second)
	if p := d.Phi(); p < 8 {
		t.Fatalf("3 s of silence on a 1 s cadence: phi %.2f", p)
	}
}

func TestMinStdDevPreventsBlipFalsePositive(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	d := phiaccrual.New(phiaccrual.Config{MinStdDev: 200 * time.Millisecond}, clk)
	for range 100 {
		d.Heartbeat()
		clk.Advance(500 * time.Millisecond) // perfectly steady LAN
	}
	clk.Advance(20 * time.Millisecond) // one late packet
	if !d.Available(8) {
		t.Fatal("a 20 ms blip must not mark the node dead")
	}
}

// ExampleDetector monitors a branch-site gateway over SD-WAN.
func ExampleDetector() {
	clk := clock.NewFake(time.Unix(0, 0))
	gw := phiaccrual.New(phiaccrual.Config{MinStdDev: 100 * time.Millisecond, AcceptablePause: 500 * time.Millisecond}, clk)
	for range 20 {
		gw.Heartbeat()
		clk.Advance(time.Second)
	}
	fmt.Println("after 1s:", gw.Available(8))
	clk.Advance(10 * time.Second)
	fmt.Println("after 11s:", gw.Available(8))
	// Output:
	// after 1s: true
	// after 11s: false
}
