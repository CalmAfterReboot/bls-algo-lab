// Package canary decides whether to promote or roll back a canary by
// comparing its latency distribution with the baseline's.
//
// The Mann-Whitney U test is non-parametric: it ranks both samples together
// and asks whether canary values tend to rank higher than baseline values,
// without assuming a bell curve. Latency is skewed and often bimodal, which
// is exactly where mean-based gates fail: a release that times out 5% of
// users can leave the mean almost unchanged. The in-repo test uses the
// normal approximation with tie and continuity corrections (adequate from
// roughly 20 samples per side); adapters/moremath calls
// github.com/aclements/go-moremath/stats.MannWhitneyUTest, which computes
// exact p-values for small samples. Gate also checks the p99 ratio and waits
// for MinSamples before deciding.
package canary

import (
	"math"
	"sort"
)

// UTest returns the one-sided p-value for "canary is greater than baseline".
type UTest func(canary, baseline []float64) (p float64, err error)

// MannWhitneyGreater is the in-repo UTest.
func MannWhitneyGreater(canary, baseline []float64) (float64, error) {
	n1, n2 := float64(len(canary)), float64(len(baseline))
	if n1 == 0 || n2 == 0 {
		return 1, nil
	}
	type obs struct {
		v      float64
		canary bool
	}
	all := make([]obs, 0, len(canary)+len(baseline))
	for _, v := range canary {
		all = append(all, obs{v, true})
	}
	for _, v := range baseline {
		all = append(all, obs{v, false})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].v < all[j].v })
	var rankSum, tieTerm float64
	for i := 0; i < len(all); {
		j := i
		for j < len(all) && all[j].v == all[i].v {
			j++
		}
		avg := float64(i+j+1) / 2 // average of 1-based ranks i+1..j
		t := float64(j - i)
		tieTerm += t*t*t - t
		for k := i; k < j; k++ {
			if all[k].canary {
				rankSum += avg
			}
		}
		i = j
	}
	u := rankSum - n1*(n1+1)/2
	n := n1 + n2
	sigma := math.Sqrt(n1 * n2 / 12 * ((n + 1) - tieTerm/(n*(n-1))))
	if sigma == 0 {
		return 1, nil
	}
	z := (u - n1*n2/2 - 0.5) / sigma
	return 0.5 * math.Erfc(z/math.Sqrt2), nil
}

// Verdict is the gate's decision.
type Verdict string

// Verdicts.
const (
	Wait     Verdict = "wait"
	Promote  Verdict = "promote"
	Rollback Verdict = "rollback"
)

// Gate holds the decision policy.
type Gate struct {
	Test        UTest
	Alpha       float64 // e.g. 0.01
	MinSamples  int     // per side
	MaxP99Ratio float64 // e.g. 1.2
}

// Decide compares latency samples (any unit).
func (g Gate) Decide(canary, baseline []float64) (Verdict, string, error) {
	if len(canary) < g.MinSamples || len(baseline) < g.MinSamples {
		return Wait, "not enough samples yet", nil
	}
	test := g.Test
	if test == nil {
		test = MannWhitneyGreater
	}
	p, err := test(canary, baseline)
	if err != nil {
		return Wait, "", err
	}
	if p < g.Alpha {
		return Rollback, "canary latency distribution is significantly higher", nil
	}
	if r := P99(canary) / max(P99(baseline), 1e-9); g.MaxP99Ratio > 0 && r > g.MaxP99Ratio {
		return Rollback, "canary p99 exceeds the allowed ratio", nil
	}
	return Promote, "no regression detected", nil
}

// P99 returns the nearest-rank 99th percentile.
func P99(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[int(math.Ceil(0.99*float64(len(s))))-1]
}
