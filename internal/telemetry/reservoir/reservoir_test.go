package reservoir_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/telemetry/reservoir"
)

func TestUniformInclusion(t *testing.T) {
	r := randx.NewDeterministic(11)
	counts := make([]int, 100)
	const trials = 20_000
	for range trials {
		s := reservoir.New[int](10, r)
		for i := range 100 {
			s.Offer(i)
		}
		for _, v := range s.Sample() {
			counts[v]++
		}
	}
	want := trials * 10 / 100 // each item kept with probability k/n = 10%
	for i, c := range counts {
		if c < want*9/10 || c > want*11/10 {
			t.Fatalf("item %d kept %d times, want about %d", i, c, want)
		}
	}
}

// ExampleSampler keeps 3 representative flows out of a day's NetFlow stream
// for deep inspection.
func ExampleSampler() {
	sample := reservoir.New[string](3, randx.NewSeeded())
	for i := range 1_000_000 {
		sample.Offer(fmt.Sprintf("flow-%d", i))
	}
	fmt.Println(len(sample.Sample()), sample.Seen())
	// Output: 3 1000000
}
