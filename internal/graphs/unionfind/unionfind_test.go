package unionfind_test

import (
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/unionfind"
)

func TestUnionFind(t *testing.T) {
	d := unionfind.New(6)
	d.Union(0, 1)
	d.Union(2, 3)
	if d.Connected(1, 2) {
		t.Fatal("separate sets reported connected")
	}
	d.Union(1, 3)
	if !d.Connected(0, 2) || d.Union(0, 3) {
		t.Fatal("transitive union failed")
	}
}

func TestLongChainStaysShallow(t *testing.T) {
	d := unionfind.New(1 << 20)
	for i := 1; i < 1<<20; i++ {
		d.Union(i-1, i)
	}
	if d.Find(0) != d.Find(1<<20-1) {
		t.Fatal("chain not merged")
	}
}

func TestSegmentationAudit(t *testing.T) {
	c := unionfind.NewClusterer()
	for _, rule := range [][2]string{{"VLAN10", "VLAN20"}, {"VLAN30", "DMZ"}} {
		c.Link(rule[0], rule[1])
	}
	if c.Same("VLAN10", "DMZ") {
		t.Fatal("staff and DMZ should be isolated")
	}
	c.Link("VLAN20", "VLAN30") // an over-broad allow rule
	if !c.Same("VLAN10", "DMZ") {
		t.Fatal("bridge path not detected")
	}
}

// ExampleClusterer merges SIEM alerts that share an IP or user into incidents.
func ExampleClusterer() {
	c := unionfind.NewClusterer()
	alerts := []struct{ id, ip, user string }{
		{"A1", "10.0.0.5", "bob"}, {"A2", "10.0.0.5", "carol"},
		{"A3", "172.16.1.9", "carol"}, {"A4", "192.0.2.77", "dave"},
	}
	for _, a := range alerts {
		c.Link(a.id, "ip:"+a.ip)
		c.Link(a.id, "user:"+a.user)
	}
	for _, g := range c.Groups() {
		var ids []string
		for _, k := range g {
			if k[0] == 'A' {
				ids = append(ids, k)
			}
		}
		fmt.Println(ids)
	}
	// Output:
	// [A1 A2 A3]
	// [A4]
}
