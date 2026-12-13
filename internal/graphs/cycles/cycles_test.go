package cycles_test

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/cycles"
)

func TestFind(t *testing.T) {
	if c := cycles.Find(cycles.MapGraph{"a": {"b"}, "b": {"c"}}); c != nil {
		t.Fatalf("DAG reported cycle %v", c)
	}
	c := cycles.Find(cycles.MapGraph{"a": {"b"}, "b": {"c"}, "c": {"a"}})
	if !slices.Equal(c, []string{"a", "b", "c", "a"}) {
		t.Fatalf("got %v", c)
	}
	if c := cycles.Find(cycles.MapGraph{"self": {"self"}}); !slices.Equal(c, []string{"self", "self"}) {
		t.Fatalf("self loop: %v", c)
	}
}

func TestDeepGraphDoesNotOverflow(t *testing.T) {
	g := cycles.MapGraph{}
	for i := range 1_000_000 {
		g[strconv.Itoa(i)] = []string{strconv.Itoa(i + 1)}
	}
	if cycles.Find(g) != nil {
		t.Fatal("chain has no cycle")
	}
}

// ExampleFind validates group nesting before a sync job expands it.
func ExampleFind() {
	nesting := cycles.MapGraph{
		"SG-Staff":    {"SG-Teachers"},
		"SG-Teachers": {"SG-Heads"},
		"SG-Heads":    {"SG-Staff"}, // someone nested a parent inside its child
	}
	if loop := cycles.Find(nesting); loop != nil {
		fmt.Println("refusing to expand, cycle:", loop)
	}
	// Output: refusing to expand, cycle: [SG-Heads SG-Staff SG-Teachers SG-Heads]
}
