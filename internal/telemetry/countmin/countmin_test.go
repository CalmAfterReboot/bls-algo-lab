package countmin_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/telemetry/countmin"
)

func TestNeverUndercountsAndBounded(t *testing.T) {
	s, err := countmin.NewWithEstimates(0.001, 0.01)
	if err != nil {
		t.Fatal(err)
	}
	if w, d := s.Dims(); w != 2719 || d != 5 {
		t.Fatalf("dims %d x %d", w, d)
	}
	r := rand.New(rand.NewPCG(7, 7))
	truth := map[string]uint64{}
	var total uint64
	for range 200_000 {
		k := fmt.Sprintf("ip-%d", r.IntN(20_000))
		truth[k]++
		total++
		s.Add([]byte(k), 1)
	}
	over := 0
	for k, c := range truth {
		e := s.Estimate([]byte(k))
		if e < c {
			t.Fatalf("undercount %s: %d < %d", k, e, c)
		}
		if float64(e-c) > 0.001*float64(total) {
			over++
		}
	}
	if float64(over)/float64(len(truth)) > 0.01 {
		t.Fatalf("%d of %d estimates beyond epsilon*N", over, len(truth))
	}
}

// ExampleTopK finds DDoS top talkers in fixed memory.
func ExampleTopK() {
	s, _ := countmin.NewWithEstimates(0.0005, 0.001)
	top := countmin.NewTopK(s, 2)
	for i := range 10_000 {
		top.Add(fmt.Sprintf("10.9.%d.%d", i%50, i%7), 1) // background noise
	}
	for range 5_000 {
		top.Add("203.0.113.66", 1)
	}
	for range 3_000 {
		top.Add("198.51.100.13", 1)
	}
	fmt.Println(top.Top())
	// Output: [203.0.113.66 198.51.100.13]
}
