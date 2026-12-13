package scc_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/scc"
)

func TestTarjan(t *testing.T) {
	g := scc.MapGraph{
		"a": {"b"}, "b": {"c"}, "c": {"a", "d"},
		"d": {"e"}, "e": {"d"},
		"f": {"a"},
	}
	got := scc.Tarjan(g)
	want := [][]string{{"d", "e"}, {"a", "b", "c"}, {"f"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// ExampleClusters finds roles that are privilege-equivalent: removing a single
// edge inside a cluster does not reduce anyone's effective access.
func ExampleClusters() {
	canAssume := scc.MapGraph{
		"DeployRole":  {"BackupRole"},
		"BackupRole":  {"BreakGlass"},
		"BreakGlass":  {"DeployRole"},
		"ReadOnly":    {"DeployRole"},
		"MonitorRole": nil,
	}
	fmt.Println(scc.Clusters(canAssume))
	// Output: [[BackupRole BreakGlass DeployRole]]
}
