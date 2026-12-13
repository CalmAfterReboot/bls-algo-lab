package ewma_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/telemetry/ewma"
)

func TestHalfLife(t *testing.T) {
	e := ewma.NewHalfLife(10)
	e.Add(0)
	for range 10 {
		e.Add(100)
	}
	if v := e.Value(); math.Abs(v-50) > 0.5 {
		t.Fatalf("after one half-life the gap should halve: %v", v)
	}
}

func TestTimeDecayHonoursGaps(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	d := ewma.NewTimeDecay(time.Minute, clk)
	d.Add(0)
	clk.Advance(10 * time.Minute) // long silence: the new sample should dominate
	d.Add(100)
	if d.Value() < 99 {
		t.Fatalf("value %v", d.Value())
	}
}

// ExampleDetector alerts on an authentication-failure spike per minute.
func ExampleDetector() {
	det := ewma.NewDetector(0.1, 4, 20)
	normal := []float64{3, 5, 4, 6, 2, 4, 5, 3, 4, 6, 5, 4, 3, 5, 4, 6, 4, 5, 3, 4, 5, 4}
	for _, x := range normal {
		det.Observe(x)
	}
	fmt.Println("6 failures:", det.Observe(6))
	fmt.Println("240 failures:", det.Observe(240)) // password spraying
	// Output:
	// 6 failures: false
	// 240 failures: true
}
