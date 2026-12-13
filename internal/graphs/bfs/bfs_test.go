package bfs_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/bfs"
)

func iam() bfs.MapGraph {
	return bfs.MapGraph{
		"Helpdesk":       {"Group_IT", "ReadOnly_Audit"},
		"Group_IT":       {"AppOwner_Svc", "VM_Contributor"},
		"AppOwner_Svc":   {"KeyVault_Admin", "Helpdesk"}, // circular nesting
		"KeyVault_Admin": {"GlobalAdmin"},
		"VM_Contributor": {"KeyVault_Admin"},
	}
}

func TestShortestAttackPath(t *testing.T) {
	p, err := bfs.ShortestPath(context.Background(), iam(), "Helpdesk", "GlobalAdmin", bfs.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Helpdesk", "Group_IT", "AppOwner_Svc", "KeyVault_Admin", "GlobalAdmin"}
	if !slices.Equal(p, want) {
		t.Fatalf("got %v", p)
	}
}

func TestLimitsAndCycles(t *testing.T) {
	ctx := context.Background()
	if _, err := bfs.ShortestPath(ctx, iam(), "Helpdesk", "GlobalAdmin", bfs.Limits{MaxDepth: 2}); !errors.Is(err, bfs.ErrNoPath) {
		t.Fatalf("depth limit: %v", err)
	}
	if _, err := bfs.ShortestPath(ctx, iam(), "Helpdesk", "nowhere", bfs.Limits{MaxVisited: 3}); !errors.Is(err, bfs.ErrBudget) {
		t.Fatalf("budget: %v", err)
	}
	r, _ := bfs.BlastRadius(ctx, iam(), "Group_IT", 2, bfs.Limits{})
	if r["KeyVault_Admin"] != 2 || r["Helpdesk"] != 2 || len(r) != 5 {
		t.Fatalf("radius %v", r)
	}
}

// ExampleShortestPath prints the attack path an access review must break.
func ExampleShortestPath() {
	path, err := bfs.ShortestPath(context.Background(), iam(), "Helpdesk", "GlobalAdmin", bfs.Limits{MaxVisited: 100_000})
	fmt.Println(len(path)-1, "hops:", path, err)
	// Output: 4 hops: [Helpdesk Group_IT AppOwner_Svc KeyVault_Admin GlobalAdmin] <nil>
}
