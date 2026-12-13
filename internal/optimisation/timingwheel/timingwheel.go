// Package timingwheel is a hierarchical timing wheel: O(1) timer insert and
// cancel for very large numbers of timeouts (idle connections, session
// expiry, retransmit timers, lease renewals).
//
// A heap of timers costs O(log n) per insert and per expiry. A wheel is an
// array of Slots buckets, each covering one Tick; a timer due in d ticks goes
// in bucket (now+d) mod Slots. To reach far deadlines without a huge array,
// wheels are stacked: level L buckets cover Slots^L ticks each, so Levels
// levels span Slots^Levels ticks in total. Every timer stores its absolute
// expiry tick. When the current tick crosses a level-L bucket boundary, that
// bucket's timers are cascaded (re-inserted) into finer levels. Each timer
// therefore moves at most Levels times before it fires. This is the design
// used by Kafka's purgatory and Netty's HashedWheelTimer; the Linux kernel's
// timer wheel is a variant of it.
//
// Precision is one Tick: a timer fires on the first tick at or after its
// deadline, never before. Deadlines beyond the horizon are refused
// (ErrTooFar) rather than silently clamped. Callbacks run outside the lock,
// on the goroutine calling Advance, so keep them short or hand work off.
package timingwheel

import (
	"context"
	"sync"
	"time"
)

// Error is the package's constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrTooFar is returned for deadlines beyond Slots^Levels ticks.
const ErrTooFar = Error("timingwheel: deadline beyond horizon")

// ID identifies a scheduled timer.
type ID uint64

type entry struct {
	id     ID
	expiry int64
	fn     func()
	level  int
	slot   int
}

// Options configures a Wheel.
type Options struct {
	Tick   time.Duration // bucket width (default 10ms)
	Slots  int           // buckets per level (default 256)
	Levels int           // number of levels (default 4)
}

// Wheel is a concurrency-safe hierarchical timing wheel.
type Wheel struct {
	mu      sync.Mutex
	opt     Options
	start   time.Time
	cur     int64
	horizon int64
	spans   []int64 // spans[L] = Slots^L
	buckets [][]map[ID]*entry
	byID    map[ID]*entry
	nextID  ID
}

// New returns a wheel whose tick 0 is start.
func New(start time.Time, opt Options) *Wheel {
	if opt.Tick <= 0 {
		opt.Tick = 10 * time.Millisecond
	}
	if opt.Slots < 2 {
		opt.Slots = 256
	}
	if opt.Levels < 1 {
		opt.Levels = 4
	}
	w := &Wheel{opt: opt, start: start, byID: map[ID]*entry{}}
	span := int64(1)
	for range opt.Levels {
		w.spans = append(w.spans, span)
		lvl := make([]map[ID]*entry, opt.Slots)
		for i := range lvl {
			lvl[i] = map[ID]*entry{}
		}
		w.buckets = append(w.buckets, lvl)
		span *= int64(opt.Slots)
	}
	w.horizon = span
	return w
}

// Horizon is the furthest deadline the wheel accepts, relative to now.
func (w *Wheel) Horizon() time.Duration { return time.Duration(w.horizon-1) * w.opt.Tick }

// Schedule runs fn on the first tick at or after deadline.
func (w *Wheel) Schedule(deadline time.Time, fn func()) (ID, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	d := deadline.Sub(w.start)
	exp := int64(d / w.opt.Tick)
	if d%w.opt.Tick > 0 {
		exp++ // round up: never fire early
	}
	if exp <= w.cur {
		exp = w.cur + 1 // already due: fire on the next tick
	}
	if exp-w.cur >= w.horizon {
		return 0, ErrTooFar
	}
	w.nextID++
	e := &entry{id: w.nextID, expiry: exp, fn: fn}
	w.byID[e.id] = e
	w.place(e)
	return e.id, nil
}

// place puts e in the coarsest level whose bucket boundary it has not reached.
func (w *Wheel) place(e *entry) {
	diff := e.expiry - w.cur
	lvl := 0
	for lvl+1 < w.opt.Levels && diff >= w.spans[lvl+1] {
		lvl++
	}
	e.level = lvl
	e.slot = int((e.expiry / w.spans[lvl]) % int64(w.opt.Slots))
	w.buckets[lvl][e.slot][e.id] = e
}

// Stop cancels a timer. It reports false if the timer already fired or
// was stopped.
func (w *Wheel) Stop(id ID) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	e, ok := w.byID[id]
	if !ok {
		return false
	}
	delete(w.buckets[e.level][e.slot], id)
	delete(w.byID, id)
	return true
}

// Len reports the number of pending timers.
func (w *Wheel) Len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.byID)
}

// Advance moves the wheel to now, firing every timer that has come due, and
// returns how many fired. An empty wheel jumps straight to now.
func (w *Wheel) Advance(now time.Time) int {
	target := int64(now.Sub(w.start) / w.opt.Tick)
	var due []func()
	w.mu.Lock()
	for w.cur < target {
		if len(w.byID) == 0 {
			w.cur = target
			break
		}
		w.cur++
		for lvl := w.opt.Levels - 1; lvl >= 1; lvl-- { // cascade coarse to fine
			if w.cur%w.spans[lvl] != 0 {
				continue
			}
			slot := int((w.cur / w.spans[lvl]) % int64(w.opt.Slots))
			b := w.buckets[lvl][slot]
			w.buckets[lvl][slot] = map[ID]*entry{}
			for _, e := range b {
				w.place(e)
			}
		}
		slot := int(w.cur % int64(w.opt.Slots))
		for id, e := range w.buckets[0][slot] {
			if e.expiry <= w.cur {
				delete(w.buckets[0][slot], id)
				delete(w.byID, id)
				due = append(due, e.fn)
			}
		}
	}
	w.mu.Unlock()
	for _, fn := range due {
		fn()
	}
	return len(due)
}

// Run advances the wheel on every value from ticks (for example
// time.NewTicker(opt.Tick).C) until ctx is done.
func (w *Wheel) Run(ctx context.Context, ticks <-chan time.Time) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case t := <-ticks:
			w.Advance(t)
		}
	}
}
