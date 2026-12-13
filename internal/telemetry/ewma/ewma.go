// Package ewma smooths noisy metrics with exponentially weighted moving
// averages and flags anomalies against the smoothed baseline.
//
// value = α·x + (1-α)·value. Old samples decay geometrically, so one float
// replaces a whole window. α sets the trade-off: small α hides short outages,
// large α alerts on every blip. Half-life n gives α = 1 - 2^(-1/n). For
// irregular sampling, TimeDecay uses α = 1 - exp(-Δt/τ), so a gap counts
// for its real duration (this is how Unix load averages and TCP's RTT
// estimator behave). Detector tracks an EW mean and EW variance and flags
// values more than K standard deviations away once warmed up.
package ewma

import (
	"math"
	"sync"
	"time"
)

// EWMA is a fixed-α average. Not goroutine-safe.
type EWMA struct {
	alpha float64
	value float64
	init  bool
}

// NewAlpha returns an EWMA with smoothing factor alpha in (0, 1].
func NewAlpha(alpha float64) *EWMA { return &EWMA{alpha: alpha} }

// NewHalfLife returns an EWMA whose weights halve every n samples.
func NewHalfLife(n float64) *EWMA { return NewAlpha(1 - math.Pow(2, -1/n)) }

// Add folds in a sample. The first sample seeds the average.
func (e *EWMA) Add(x float64) {
	if !e.init {
		e.value, e.init = x, true
		return
	}
	e.value += e.alpha * (x - e.value)
}

// Value returns the current average.
func (e *EWMA) Value() float64 { return e.value }

// Clock is the time source.
type Clock interface{ Now() time.Time }

// TimeDecay is an EWMA over irregular samples. Safe for concurrent use.
type TimeDecay struct {
	mu    sync.Mutex
	tau   time.Duration
	clock Clock
	last  time.Time
	value float64
	init  bool
}

// NewTimeDecay returns a time-constant τ average.
func NewTimeDecay(tau time.Duration, c Clock) *TimeDecay { return &TimeDecay{tau: tau, clock: c} }

// Add folds in a sample at the current time.
func (t *TimeDecay) Add(x float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.Now()
	if !t.init {
		t.value, t.last, t.init = x, now, true
		return
	}
	a := 1 - math.Exp(-float64(now.Sub(t.last))/float64(t.tau))
	t.value += a * (x - t.value)
	t.last = now
}

// Value returns the current average.
func (t *TimeDecay) Value() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.value
}

// Detector flags samples far from an EW baseline.
type Detector struct {
	mu       sync.Mutex
	alpha    float64
	k        float64
	warmup   int
	n        int
	mean     float64
	variance float64
}

// NewDetector flags samples more than k σ from the EW mean after warmup samples.
func NewDetector(alpha, k float64, warmup int) *Detector {
	return &Detector{alpha: alpha, k: k, warmup: warmup}
}

// Observe adds x and reports whether it is anomalous. Anomalies are not
// folded into the baseline, so an attack cannot become the new normal.
func (d *Detector) Observe(x float64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.n++
	if d.n == 1 {
		d.mean = x
		return false
	}
	diff := x - d.mean
	if d.n > d.warmup && math.Abs(diff) > d.k*math.Sqrt(d.variance) && d.variance > 0 {
		return true
	}
	incr := d.alpha * diff
	d.mean += incr
	d.variance = (1 - d.alpha) * (d.variance + diff*incr)
	return false
}
