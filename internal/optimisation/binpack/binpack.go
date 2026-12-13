// Package binpack places workloads (VMs, pods, CI shards) onto hosts with
// multi-dimensional First-Fit Decreasing.
//
// Sort workloads largest first, then put each on the first host with enough
// remaining capacity in every dimension. In one dimension FFD is provably
// within about 11/9 of the optimum, which is good enough for consolidation
// planning. "Largest" here means dominant share: the larger of a workload's
// CPU and memory fractions of a host. Packing on CPU alone strands memory:
// every host looks half idle while no large VM can start.
package binpack

import (
	"cmp"
	"fmt"
	"slices"
)

// Resources is a multi-dimensional size.
type Resources struct {
	CPU    float64 // vCPU
	MemGiB float64
}

func (r Resources) fits(free Resources) bool { return r.CPU <= free.CPU && r.MemGiB <= free.MemGiB }

// Workload is something to place.
type Workload struct {
	Name string
	Need Resources
}

// Host is a target with capacity.
type Host struct {
	Name     string
	Capacity Resources
}

// Plan is the result.
type Plan struct {
	Placement map[string]string // workload -> host
	Unplaced  []string
	Free      map[string]Resources
}

// FFD packs workloads onto hosts in the given host order.
func FFD(workloads []Workload, hosts []Host) Plan {
	maxCap := Resources{}
	for _, h := range hosts {
		maxCap.CPU = max(maxCap.CPU, h.Capacity.CPU)
		maxCap.MemGiB = max(maxCap.MemGiB, h.Capacity.MemGiB)
	}
	dominant := func(w Workload) float64 {
		return max(w.Need.CPU/max(maxCap.CPU, 1e-9), w.Need.MemGiB/max(maxCap.MemGiB, 1e-9))
	}
	sorted := slices.Clone(workloads)
	slices.SortStableFunc(sorted, func(a, b Workload) int {
		return cmp.Or(cmp.Compare(dominant(b), dominant(a)), cmp.Compare(a.Name, b.Name))
	})
	p := Plan{Placement: map[string]string{}, Free: map[string]Resources{}}
	for _, h := range hosts {
		p.Free[h.Name] = h.Capacity
	}
	for _, w := range sorted {
		placed := false
		for _, h := range hosts {
			if free := p.Free[h.Name]; w.Need.fits(free) {
				p.Free[h.Name] = Resources{free.CPU - w.Need.CPU, free.MemGiB - w.Need.MemGiB}
				p.Placement[w.Name] = h.Name
				placed = true
				break
			}
		}
		if !placed {
			p.Unplaced = append(p.Unplaced, w.Name)
		}
	}
	return p
}

// HostsNeeded returns how many identical hosts FFD uses for workloads.
func HostsNeeded(workloads []Workload, capacity Resources) int {
	hosts := make([]Host, len(workloads)) // upper bound: one host per workload
	for i := range hosts {
		hosts[i] = Host{Name: fmt.Sprintf("host-%04d", i), Capacity: capacity}
	}
	p := FFD(workloads, hosts)
	used := map[string]bool{}
	for _, h := range p.Placement {
		used[h] = true
	}
	return len(used)
}
