package toposort_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/toposort"
)

func pipeline() toposort.Graph {
	return toposort.Graph{
		"lint": nil, "unit-test": nil, "terraform-vpc": nil,
		"build":         {"lint", "unit-test"},
		"sbom-scan":     {"build"},
		"deploy-canary": {"sbom-scan", "terraform-vpc"},
		"canary-gate":   {"deploy-canary"},
	}
}

func TestWaves(t *testing.T) {
	w, err := toposort.Waves(pipeline())
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"lint", "terraform-vpc", "unit-test"}, {"build"}, {"sbom-scan"}, {"deploy-canary"}, {"canary-gate"}}
	if !reflect.DeepEqual(w, want) {
		t.Fatalf("got %v", w)
	}
	g := pipeline()
	g["build"] = append(g["build"], "deploy-canary")
	var ce *toposort.CycleError
	if _, err := toposort.Waves(g); !errors.As(err, &ce) || len(ce.Remaining) != 4 {
		t.Fatalf("cycle not reported: %v", err)
	}
}

func TestRunStopsOnFailure(t *testing.T) {
	var mu sync.Mutex
	ran := map[string]bool{}
	err := toposort.Runner{MaxParallel: 2}.Run(context.Background(), pipeline(), func(_ context.Context, n string) error {
		mu.Lock()
		ran[n] = true
		mu.Unlock()
		if n == "sbom-scan" {
			return errors.New("critical CVE")
		}
		return nil
	})
	if err == nil || ran["deploy-canary"] {
		t.Fatalf("deploy must not run after a failed scan: %v %v", err, ran)
	}
}

// ExampleRunner executes a release pipeline with two parallel runners.
func ExampleRunner() {
	var mu sync.Mutex
	order := map[string]int{}
	wave := 0
	_ = toposort.Runner{MaxParallel: 2}.Run(context.Background(), pipeline(), func(_ context.Context, n string) error {
		mu.Lock()
		defer mu.Unlock()
		order[n] = wave
		wave++
		return nil
	})
	fmt.Println(order["build"] > order["lint"], order["deploy-canary"] > order["terraform-vpc"])
	// Output: true true
}
