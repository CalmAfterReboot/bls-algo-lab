// Package pqueue is a binary-heap priority queue with aging, so that
// low-priority work (backups, re-indexing) is not starved by a steady stream
// of high-priority work.
//
// A plain heap pops the highest priority first: O(log n) push and pop,
// O(1) peek, stored in a slice where node i's children are 2i+1 and 2i+2.
// Its failure mode is starvation. Aging adds one priority level per
// AgingStep of waiting time:
//
//	effective(now) = priority + (now - enqueued) / step
//
// Comparing two items at the same instant, now cancels out, so the order
// depends only on priority*step - enqueued. That key is fixed at push time,
// so the heap never needs re-sorting as time passes. It is computed in
// integer nanoseconds, so ties are exact and are broken FIFO by sequence
// number. Time comes from an injected Clock; the queue is bounded (ErrFull).
package pqueue

import (
	"container/heap"
	"context"
	"sync"
	"time"
)

// Error is the package's constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrFull is returned by Push when MaxLen items are queued.
	ErrFull = Error("pqueue: queue full")
	// ErrPriority is returned for a priority outside ±MaxPriority.
	ErrPriority = Error("pqueue: priority out of range")
	// MaxPriority bounds priorities so priority*step cannot overflow int64.
	MaxPriority = 1 << 20
)

// Clock supplies the current time.
type Clock interface{ Now() time.Time }

// Item is a queued value.
type Item[T any] struct {
	Value    T
	Priority int
	Enqueued time.Time
	key      int64
	seq      uint64
}

type items[T any] []Item[T]

func (h items[T]) Len() int { return len(h) }
func (h items[T]) Less(i, j int) bool {
	if h[i].key != h[j].key {
		return h[i].key > h[j].key
	}
	return h[i].seq < h[j].seq
}
func (h items[T]) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *items[T]) Push(x any)   { *h = append(*h, x.(Item[T])) }
func (h *items[T]) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// Options configures a Queue.
type Options struct {
	// AgingStep is the wait that earns one priority level; 0 disables aging.
	AgingStep time.Duration
	// MaxLen bounds the queue (default 10,000).
	MaxLen int
}

// Queue is a concurrency-safe aging priority queue.
type Queue[T any] struct {
	mu    sync.Mutex
	h     items[T]
	clk   Clock
	base  time.Time
	opt   Options
	seq   uint64
	ready chan struct{}
}

// New returns an empty queue.
func New[T any](clk Clock, opt Options) *Queue[T] {
	if opt.MaxLen <= 0 {
		opt.MaxLen = 10_000
	}
	return &Queue[T]{clk: clk, base: clk.Now(), opt: opt, ready: make(chan struct{}, 1)}
}

// Push enqueues v.
func (q *Queue[T]) Push(v T, priority int) error {
	if priority > MaxPriority || priority < -MaxPriority {
		return ErrPriority
	}
	now := q.clk.Now()
	q.mu.Lock()
	if len(q.h) >= q.opt.MaxLen {
		q.mu.Unlock()
		return ErrFull
	}
	key := int64(priority)
	if q.opt.AgingStep > 0 {
		key = int64(priority)*int64(q.opt.AgingStep) - int64(now.Sub(q.base))
	}
	q.seq++
	heap.Push(&q.h, Item[T]{Value: v, Priority: priority, Enqueued: now, key: key, seq: q.seq})
	q.mu.Unlock()
	q.signal()
	return nil
}

func (q *Queue[T]) signal() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

// Pop removes the item with the highest effective priority.
func (q *Queue[T]) Pop() (Item[T], bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.h) == 0 {
		return Item[T]{}, false
	}
	it := heap.Pop(&q.h).(Item[T])
	if len(q.h) > 0 {
		q.signal() // keep other waiters moving
	}
	return it, true
}

// PopWait blocks until an item is available or ctx is done.
func (q *Queue[T]) PopWait(ctx context.Context) (Item[T], error) {
	for {
		if it, ok := q.Pop(); ok {
			return it, nil
		}
		select {
		case <-q.ready:
		case <-ctx.Done():
			return Item[T]{}, ctx.Err()
		}
	}
}

// Len reports the number of queued items.
func (q *Queue[T]) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.h)
}

// Effective reports its priority including aging at the current time.
func (q *Queue[T]) Effective(it Item[T]) float64 {
	if q.opt.AgingStep <= 0 {
		return float64(it.Priority)
	}
	return float64(it.Priority) + float64(q.clk.Now().Sub(it.Enqueued))/float64(q.opt.AgingStep)
}
