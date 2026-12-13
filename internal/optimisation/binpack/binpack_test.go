package binpack_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/binpack"
)

func w(name string, cpu, mem float64) binpack.Workload {
	return binpack.Workload{Name: name, Need: binpack.Resources{CPU: cpu, MemGiB: mem}}
}

func TestRespectsEveryDimension(t *testing.T) {
	hosts := []binpack.Host{{Name: "hv1", Capacity: binpack.Resources{CPU: 16, MemGiB: 64}}}
	p := binpack.FFD([]binpack.Workload{w("sql", 2, 48), w("cache", 2, 24)}, hosts)
	if len(p.Unplaced) != 1 || p.Unplaced[0] != "cache" {
		t.Fatalf("memory must be honoured even with idle CPU: %+v", p)
	}
}

func TestFFDBeatsArrivalOrder(t *testing.T) {
	cap := binpack.Resources{CPU: 10, MemGiB: 10}
	var items []binpack.Workload
	for i, s := range []float64{2, 5, 4, 7, 1, 3, 8} {
		items = append(items, w(fmt.Sprint(i), s, s))
	}
	if n := binpack.HostsNeeded(items, cap); n != 3 { // total 30 -> 3 is optimal
		t.Fatalf("FFD used %d hosts", n)
	}
}

// ExampleFFD plans a Hyper-V or Proxmox consolidation.
func ExampleFFD() {
	hosts := []binpack.Host{
		{Name: "hv-01", Capacity: binpack.Resources{CPU: 32, MemGiB: 256}},
		{Name: "hv-02", Capacity: binpack.Resources{CPU: 32, MemGiB: 256}},
	}
	vms := []binpack.Workload{w("sql-01", 8, 128), w("rds-01", 16, 64), w("dc-01", 2, 8), w("file-01", 4, 32), w("sql-02", 8, 128)}
	p := binpack.FFD(vms, hosts)
	fmt.Println(p.Placement["sql-01"], p.Placement["sql-02"], p.Placement["rds-01"], len(p.Unplaced))
	// Output: hv-01 hv-02 hv-01 0
}
