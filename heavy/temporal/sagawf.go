// Package sagawf runs the saga pattern as a Temporal workflow, which adds what
// the in-repo internal/distributed/saga orchestrator cannot give you: the
// saga's progress is durably recorded by the Temporal server, so a worker
// crash mid-saga resumes on another worker at the same step instead of
// leaving a half-applied change.
//
// Verified against go.temporal.io/sdk v1.52.0 source:
// workflow/activity_options.go:21 WithActivityOptions(ctx, ActivityOptions);
// internal/activity.go:110 ActivityOptions (StartToCloseTimeout, RetryPolicy);
// workflow/workflow.go:300 ExecuteActivity(ctx Context, activity any, args ...any) Future
// (activity may be a registered name); internal/internal_workflow.go:363
// Future.Get(ctx, valuePtr); workflow/context.go:128
// NewDisconnectedContext(parent) (Context, CancelFunc) — the documented way
// to run clean-up after the workflow context is cancelled;
// workflow/workflow.go:379 GetInfo; temporal/error.go:190
// NewNonRetryableApplicationError.
//
// Workflow code must be deterministic: no time.Now, no math/rand, no maps
// iterated for ordering, no direct I/O. Every side effect lives in an
// activity, and every activity must be idempotent because Temporal retries it.
package sagawf

import (
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// Step names a forward activity and its compensating activity.
type Step struct {
	Do         string
	Compensate string // empty when the step needs no undo
	Payload    []byte
}

// Input is what every activity receives. IdempotencyKey is stable across
// retries and across worker restarts: use it as the dedupe key downstream.
type Input struct {
	IdempotencyKey string
	Payload        []byte
}

// Options are the activity timeouts and retry limits.
type Options struct {
	StartToClose time.Duration // default 1m
	MaxAttempts  int32         // default 5
}

// Workflow runs steps in order and compensates completed steps in reverse
// order on failure. Register it with worker.RegisterWorkflow(sagawf.Workflow).
func Workflow(ctx workflow.Context, steps []Step, opt Options) error {
	if opt.StartToClose <= 0 {
		opt.StartToClose = time.Minute
	}
	if opt.MaxAttempts <= 0 {
		opt.MaxAttempts = 5
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: opt.StartToClose,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: opt.MaxAttempts},
	})
	runID := workflow.GetInfo(ctx).WorkflowExecution.ID
	key := func(i int, name string) string { return fmt.Sprintf("%s/%d/%s", runID, i, name) }

	var done []int
	for i, s := range steps {
		err := workflow.ExecuteActivity(ctx, s.Do, Input{IdempotencyKey: key(i, s.Do), Payload: s.Payload}).Get(ctx, nil)
		if err == nil {
			done = append(done, i)
			continue
		}
		// Compensate on a context that survives cancellation of the workflow.
		dctx, cancel := workflow.NewDisconnectedContext(ctx)
		defer cancel()
		var cerrs []error
		for j := len(done) - 1; j >= 0; j-- {
			c := steps[done[j]]
			if c.Compensate == "" {
				continue
			}
			in := Input{IdempotencyKey: key(done[j], c.Compensate), Payload: c.Payload}
			if cerr := workflow.ExecuteActivity(dctx, c.Compensate, in).Get(dctx, nil); cerr != nil {
				cerrs = append(cerrs, fmt.Errorf("%s: %w", c.Compensate, cerr))
			}
		}
		if len(cerrs) > 0 {
			return temporal.NewNonRetryableApplicationError(
				fmt.Sprintf("step %s failed and compensation is incomplete", s.Do),
				"SagaCompensationIncomplete", errors.Join(append([]error{err}, cerrs...)...))
		}
		return temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("step %s failed; saga rolled back", s.Do), "SagaRolledBack", err)
	}
	return nil
}
