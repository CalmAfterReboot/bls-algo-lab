// Package phiaccrual implements the φ accrual failure detector (Hayashibara
// et al., 2004), used by Cassandra and Akka.
//
// Instead of a fixed timeout, it learns the distribution of heartbeat
// inter-arrival times (mean and standard deviation over a sliding window) and
// reports suspicion φ = -log10(P(a heartbeat arrives later than now)). φ = 1
// means about a 10% chance the node is still alive and just late; φ = 8 means
// roughly 1 in 10^8. Callers pick a threshold that fits the link: jittery WAN
// and SD-WAN links get fewer false failovers than with a fixed timeout.
// MinStdDev stops a perfectly steady LAN from making φ explode on a single
// 20 ms blip, and AcceptablePause absorbs known GC or VM pauses.
package phiaccrual

import (
	"math"
	"sync"
	"time"
)

// Clock is the time source.
type Clock interface{ Now() time.Time }

// Config tunes the detector.
type Config struct {
	Window          int           // samples kept (default 100)
	MinStdDev       time.Duration // floor on σ (default 100 ms)
	AcceptablePause time.Duration // added to the mean
	FirstInterval   time.Duration // bootstrap estimate (default 1 s)
}

// Detector tracks one peer. Safe for concurrent use.
type Detector struct {
	mu      sync.Mutex
	cfg     Config
	clock   Clock
	samples []float64 // ms, ring buffer
	next    int
	full    bool
	last    time.Time
}

// New returns a detector that has not yet seen a heartbeat.
func New(cfg Config, c Clock) *Detector {
	if cfg.Window <= 0 {
		cfg.Window = 100
	}
	if cfg.MinStdDev <= 0 {
		cfg.MinStdDev = 100 * time.Millisecond
	}
	if cfg.FirstInterval <= 0 {
		cfg.FirstInterval = time.Second
	}
	return &Detector{cfg: cfg, clock: c, samples: make([]float64, 0, cfg.Window)}
}

// Heartbeat records an arrival.
func (d *Detector) Heartbeat() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.clock.Now()
	if d.last.IsZero() {
		// Seed with the expected interval so φ is meaningful immediately.
		ms := float64(d.cfg.FirstInterval.Milliseconds())
		d.add(ms - ms/4)
		d.add(ms + ms/4)
	} else {
		d.add(float64(now.Sub(d.last).Milliseconds()))
	}
	d.last = now
}

func (d *Detector) add(ms float64) {
	if len(d.samples) < d.cfg.Window {
		d.samples = append(d.samples, ms)
		return
	}
	d.samples[d.next] = ms
	d.next = (d.next + 1) % d.cfg.Window
}

// Phi returns current suspicion (0 before the first heartbeat).
func (d *Detector) Phi() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.last.IsZero() {
		return 0
	}
	var sum, sq float64
	for _, s := range d.samples {
		sum += s
	}
	mean := sum / float64(len(d.samples))
	for _, s := range d.samples {
		sq += (s - mean) * (s - mean)
	}
	std := math.Max(math.Sqrt(sq/float64(len(d.samples))), float64(d.cfg.MinStdDev.Milliseconds()))
	mean += float64(d.cfg.AcceptablePause.Milliseconds())
	elapsed := float64(d.clock.Now().Sub(d.last).Milliseconds())
	pLater := 0.5 * math.Erfc((elapsed-mean)/(std*math.Sqrt2))
	if pLater < 1e-300 {
		return 300 // beyond float64 precision: certainly suspected
	}
	return -math.Log10(pLater)
}

// Available reports whether φ is below threshold (8 is a common default).
func (d *Detector) Available(threshold float64) bool { return d.Phi() < threshold }
