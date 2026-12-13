package canary_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/canary"
)

func latencies(r *rand.Rand, n int, mu float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = mu * (1 + 0.2*r.NormFloat64())
	}
	return out
}

func TestDetectsShiftNotNoise(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 9))
	base := latencies(r, 200, 100)
	same := latencies(r, 200, 100)
	slower := latencies(r, 200, 115)
	if p, _ := canary.MannWhitneyGreater(same, base); p < 0.01 {
		t.Fatalf("false alarm p=%v", p)
	}
	if p, _ := canary.MannWhitneyGreater(slower, base); p > 0.001 {
		t.Fatalf("missed a 15%% regression p=%v", p)
	}
}

func TestBimodalRegressionCaughtByP99(t *testing.T) {
	base := make([]float64, 1000)
	cand := make([]float64, 1000)
	for i := range base {
		base[i], cand[i] = 50, 50
		if i%20 == 0 {
			cand[i] = 5000 // 5% of users time out; the median is unchanged
		}
	}
	g := canary.Gate{Alpha: 0.01, MinSamples: 100, MaxP99Ratio: 1.5}
	if v, _, _ := g.Decide(cand, base); v != canary.Rollback {
		t.Fatalf("verdict %v", v)
	}
}

// ExampleGate is the analysis step of a progressive rollout.
func ExampleGate() {
	r := rand.New(rand.NewPCG(1, 2))
	gate := canary.Gate{Alpha: 0.01, MinSamples: 50, MaxP99Ratio: 1.3} // Test: moremath.Greater for exact small-sample p-values
	baseline := latencies(r, 300, 80)
	v, why, _ := gate.Decide(latencies(r, 20, 80), baseline)
	fmt.Println(v, "-", why)
	v, why, _ = gate.Decide(latencies(r, 300, 81), baseline)
	fmt.Println(v, "-", why)
	// Output:
	// wait - not enough samples yet
	// promote - no regression detected
}
