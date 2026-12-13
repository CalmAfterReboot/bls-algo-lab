package swim_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/swim"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestPrecedenceAndTimeout(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	tb := swim.New("n1", clk, 5*time.Second)
	tb.Apply(swim.Update{Name: "n2", Incarnation: 1, Status: swim.Alive})
	if _, ok := tb.Apply(swim.Update{Name: "n2", Incarnation: 0, Status: swim.Suspect}); ok {
		t.Fatal("stale suspicion must not override a newer alive")
	}
	if _, ok := tb.Apply(swim.Update{Name: "n2", Incarnation: 1, Status: swim.Suspect}); !ok {
		t.Fatal("suspect{1} must override alive{1}")
	}
	if _, ok := tb.Apply(swim.Update{Name: "n2", Incarnation: 2, Status: swim.Alive}); !ok {
		t.Fatal("refutation alive{2} must clear suspicion")
	}
	tb.Apply(swim.Update{Name: "n2", Incarnation: 2, Status: swim.Suspect})
	clk.Advance(5 * time.Second)
	if dead := tb.Tick(); len(dead) != 1 || dead[0].Status != swim.Dead {
		t.Fatalf("suspicion should expire to dead: %v", dead)
	}
	if _, ok := tb.Apply(swim.Update{Name: "n2", Incarnation: 2, Status: swim.Alive}); ok {
		t.Fatal("alive with the same incarnation must not resurrect a dead member")
	}
	if _, ok := tb.Apply(swim.Update{Name: "n2", Incarnation: 3, Status: swim.Alive}); !ok {
		t.Fatal("a newer incarnation rejoins")
	}
}

func TestSelfRefutes(t *testing.T) {
	tb := swim.New("n1", clock.System{}, time.Second)
	re, ok := tb.Apply(swim.Update{Name: "n1", Incarnation: 0, Status: swim.Suspect})
	if !ok || re.Status != swim.Alive || re.Incarnation != 1 {
		t.Fatalf("refutation %+v", re)
	}
	if swim.ValidateKey(make([]byte, 20)) == nil || swim.ValidateKey(make([]byte, 32)) != nil {
		t.Fatal("key length validation")
	}
}

// ExampleTable shows a branch-gateway fleet converging after a missed ping.
func ExampleTable() {
	clk := clock.NewFake(time.Unix(0, 0))
	view := swim.New("gw-hq", clk, 10*time.Second)
	view.Apply(swim.Update{Name: "gw-north", Status: swim.Alive})
	view.Apply(swim.Update{Name: "gw-north", Status: swim.Suspect}) // pings timed out
	clk.Advance(3 * time.Second)
	view.Apply(swim.Update{Name: "gw-north", Incarnation: 1, Status: swim.Alive}) // it refuted
	for _, m := range view.Members() {
		fmt.Println(m.Name, m.Status, m.Incarnation)
	}
	// Output:
	// gw-hq alive 0
	// gw-north alive 1
}
