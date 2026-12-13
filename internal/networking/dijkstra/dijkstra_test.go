package dijkstra_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/dijkstra"
)

func wan() dijkstra.MapGraph {
	return dijkstra.MapGraph{
		"hq":     {{To: "dc1", Weight: 12.5}, {To: "school", Weight: 45}},
		"dc1":    {{To: "school", Weight: 8}, {To: "dc2", Weight: 3}},
		"dc2":    {{To: "school", Weight: 4}},
		"school": nil,
	}
}

func TestShortest(t *testing.T) {
	path, cost, err := dijkstra.ShortestPath(context.Background(), wan(), "hq", "school")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(path, []string{"hq", "dc1", "dc2", "school"}) || cost != 19.5 {
		t.Fatalf("path %v cost %v", path, cost)
	}
}

func TestErrors(t *testing.T) {
	g := wan()
	g["dc2"] = append(g["dc2"], dijkstra.Edge{To: "hq", Weight: -1})
	if _, _, err := dijkstra.ShortestPath(context.Background(), g, "hq", "school"); !errors.Is(err, dijkstra.ErrNegativeWeight) {
		t.Fatalf("want ErrNegativeWeight, got %v", err)
	}
	if _, _, err := dijkstra.ShortestPath(context.Background(), wan(), "school", "hq"); !errors.Is(err, dijkstra.ErrUnreachable) {
		t.Fatalf("want ErrUnreachable, got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := dijkstra.ShortestPath(ctx, wan(), "hq", "school"); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

// ExampleShortestPath picks an SD-WAN route by measured latency (ms).
func ExampleShortestPath() {
	links := dijkstra.MapGraph{
		"branch": {{To: "isp-a", Weight: 9}, {To: "isp-b", Weight: 4}},
		"isp-a":  {{To: "azure", Weight: 6}},
		"isp-b":  {{To: "azure", Weight: 14}},
	}
	path, ms, _ := dijkstra.ShortestPath(context.Background(), links, "branch", "azure")
	fmt.Println(path, ms)
	// Output: [branch isp-a azure] 15
}
