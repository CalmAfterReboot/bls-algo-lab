package saga_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/saga"
)

func TestCompensatesInReverseEvenWhenCallerCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var undone []string
	step := func(name string, fail bool) saga.Step {
		return saga.Step{
			Name: name,
			Do: func(context.Context) error {
				if fail {
					cancel() // client disconnects at the worst moment
					return errors.New("licence pool empty")
				}
				return nil
			},
			Compensate: func(c context.Context) error {
				if c.Err() != nil {
					return c.Err() // would fail if not detached
				}
				undone = append(undone, name+"("+saga.IdempotencyKey(c)+")")
				return nil
			},
		}
	}
	j := &saga.MemoryJournal{}
	err := saga.New(j, time.Second).Run(ctx, "onboard-42", []saga.Step{
		step("create-user", false), step("add-groups", false), step("assign-licence", true),
	})
	var se *saga.Error
	if !errors.As(err, &se) || se.Step != "assign-licence" || se.Compensation != nil {
		t.Fatalf("got %v", err)
	}
	want := "add-groups(onboard-42/add-groups/undo) create-user(onboard-42/create-user/undo)"
	if fmt.Sprint(undone[0], " ", undone[1]) != want {
		t.Fatalf("undo order %v", undone)
	}
}

// ExampleOrchestrator onboards a member of staff across directory, licensing
// and MDM; a failure rolls back what was done.
func ExampleOrchestrator() {
	j := &saga.MemoryJournal{}
	o := saga.New(j, 30*time.Second)
	err := o.Run(context.Background(), "starter-0193", []saga.Step{
		{Name: "entra-user", Do: func(context.Context) error { return nil }, Compensate: func(context.Context) error { return nil }},
		{Name: "m365-licence", Do: func(context.Context) error { return errors.New("no seats") }},
	})
	fmt.Println(err)
	for _, e := range j.Events {
		fmt.Println(e)
	}
	// Output:
	// saga: step m365-licence failed: no seats (rolled back)
	// starter-0193 entra-user start
	// starter-0193 entra-user done
	// starter-0193 m365-licence start
	// starter-0193 m365-licence failed
	// starter-0193 entra-user compensated
}
