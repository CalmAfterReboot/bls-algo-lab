// Package saga runs multi-system workflows as a sequence of local steps, each
// with a compensating action, instead of a distributed two-phase commit.
//
// Steps run in order. If one fails, the completed steps are compensated in
// reverse order. Three details decide whether this works in production:
//  1. Compensations run on a context detached from the caller's cancellation
//     (context.WithoutCancel, the stdlib analogue of Temporal's
//     NewDisconnectedContext), so a client disconnect cannot leave a
//     half-provisioned user behind.
//  2. Every step and compensation must be idempotent, because retries happen.
//     Each call receives an idempotency key "sagaID/step" via IdempotencyKey.
//  3. Every transition is written to a Journal so an operator (or a restart)
//     can see exactly what was done and undone.
//
// heavy/temporal shows the same saga as a durable Temporal workflow.
package saga

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Step is one local transaction and its undo.
type Step struct {
	Name       string
	Do         func(ctx context.Context) error
	Compensate func(ctx context.Context) error
}

// Journal records saga events (audit and crash recovery).
type Journal interface {
	Record(ctx context.Context, sagaID, step, event string) error
}

// MemoryJournal is an in-memory Journal.
type MemoryJournal struct {
	mu     sync.Mutex
	Events []string
}

// Record implements Journal.
func (j *MemoryJournal) Record(_ context.Context, id, step, ev string) error {
	j.mu.Lock()
	j.Events = append(j.Events, id+" "+step+" "+ev)
	j.mu.Unlock()
	return nil
}

type idemKey struct{}

// IdempotencyKey returns "sagaID/step" for the running step.
func IdempotencyKey(ctx context.Context) string {
	k, _ := ctx.Value(idemKey{}).(string)
	return k
}

// Error reports a failed saga and any compensation failures.
type Error struct {
	Step         string
	Cause        error
	Compensation error // nil when every compensation succeeded
}

func (e *Error) Error() string {
	if e.Compensation != nil {
		return fmt.Sprintf("saga: step %s failed: %v; compensation incomplete: %v", e.Step, e.Cause, e.Compensation)
	}
	return fmt.Sprintf("saga: step %s failed: %v (rolled back)", e.Step, e.Cause)
}

func (e *Error) Unwrap() error { return e.Cause }

// Orchestrator runs sagas.
type Orchestrator struct {
	journal           Journal
	compensateTimeout time.Duration
}

// New wires the journal and the per-compensation timeout.
func New(j Journal, compensateTimeout time.Duration) *Orchestrator {
	return &Orchestrator{journal: j, compensateTimeout: compensateTimeout}
}

// Run executes steps; on failure it compensates and returns *Error.
func (o *Orchestrator) Run(ctx context.Context, sagaID string, steps []Step) error {
	var done []Step
	for _, s := range steps {
		sctx := context.WithValue(ctx, idemKey{}, sagaID+"/"+s.Name)
		_ = o.journal.Record(ctx, sagaID, s.Name, "start")
		err := ctx.Err()
		if err == nil {
			err = s.Do(sctx)
		}
		if err != nil {
			_ = o.journal.Record(ctx, sagaID, s.Name, "failed")
			return &Error{Step: s.Name, Cause: err, Compensation: o.compensate(ctx, sagaID, done)}
		}
		_ = o.journal.Record(ctx, sagaID, s.Name, "done")
		done = append(done, s)
	}
	return nil
}

func (o *Orchestrator) compensate(parent context.Context, sagaID string, done []Step) error {
	detached := context.WithoutCancel(parent)
	var errs []error
	for i := len(done) - 1; i >= 0; i-- {
		s := done[i]
		if s.Compensate == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.WithValue(detached, idemKey{}, sagaID+"/"+s.Name+"/undo"), o.compensateTimeout)
		err := s.Compensate(ctx)
		cancel()
		ev := "compensated"
		if err != nil {
			ev = "compensation-failed"
			errs = append(errs, fmt.Errorf("%s: %w", s.Name, err))
		}
		_ = o.journal.Record(detached, sagaID, s.Name, ev)
	}
	return errors.Join(errs...)
}
