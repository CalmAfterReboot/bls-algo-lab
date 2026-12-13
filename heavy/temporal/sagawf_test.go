package sagawf_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"

	"github.com/CalmAfterReboot/bls-algo-lab/heavy/temporal"
)

// TestRollsBackInReverse runs the workflow in Temporal's in-process test
// environment (no server needed).
func TestRollsBackInReverse(t *testing.T) {
	var s testsuite.WorkflowTestSuite
	env := s.NewTestWorkflowEnvironment()
	var mu sync.Mutex
	var calls []string
	record := func(name string, fail bool) func(context.Context, sagawf.Input) error {
		return func(context.Context, sagawf.Input) error {
			mu.Lock()
			calls = append(calls, name)
			mu.Unlock()
			if fail {
				return errors.New("licence pool exhausted")
			}
			return nil
		}
	}
	for name, fail := range map[string]bool{
		"CreateUser": false, "DeleteUser": false,
		"AddToGroups": false, "RemoveFromGroups": false,
		"AssignLicence": true,
	} {
		env.RegisterActivityWithOptions(record(name, fail), activity.RegisterOptions{Name: name})
	}
	steps := []sagawf.Step{
		{Do: "CreateUser", Compensate: "DeleteUser"},
		{Do: "AddToGroups", Compensate: "RemoveFromGroups"},
		{Do: "AssignLicence"},
	}
	env.ExecuteWorkflow(sagawf.Workflow, steps, sagawf.Options{MaxAttempts: 1})
	if !env.IsWorkflowCompleted() || env.GetWorkflowError() == nil {
		t.Fatal("workflow should fail after rolling back")
	}
	want := []string{"CreateUser", "AddToGroups", "AssignLicence", "RemoveFromGroups", "DeleteUser"}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls %v, want %v", calls, want)
	}
}
