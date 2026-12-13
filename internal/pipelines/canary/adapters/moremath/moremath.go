// Package moremath supplies a canary.UTest backed by
// github.com/aclements/go-moremath/stats (used by golang.org/x/perf).
//
// Verified against commit c8bbc672ef66 (2024-10-23; no tags): utest.go:127
// MannWhitneyUTest(x1, x2 []float64, alt LocationHypothesis) (*MannWhitneyUTestResult, error);
// LocationGreater (line 36) is "the location of the first sample is greater
// than the second"; the result has fields N1, N2, U, AltHypothesis and P.
// The package has mutable package-level variables (MannWhitneyExactLimit,
// MannWhitneyTiesExactLimit, lines 85 and 95); this adapter never writes them.
package moremath

import "github.com/aclements/go-moremath/stats"

// Greater tests whether canary latency is stochastically greater than baseline.
func Greater(canary, baseline []float64) (float64, error) {
	r, err := stats.MannWhitneyUTest(canary, baseline, stats.LocationGreater)
	if err != nil {
		return 1, err
	}
	return r.P, nil
}
