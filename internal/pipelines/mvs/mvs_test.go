package mvs_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/mvs"
)

func m(p, v string) mvs.Module { return mvs.Module{Path: p, Version: v} }

// A diamond-shaped requirement graph of the kind discussed in research.swtch.com/vgo-mvs:
// A requires B1.2 and C1.2; B1.2 requires D1.3; C1.2 requires D1.4;
// D1.3 and D1.4 require E1.2. The build list is A, B1.2, C1.2, D1.4, E1.2.
func TestRussCoxExample(t *testing.T) {
	g := mvs.MapReqs{
		m("A", "v1.0.0"): {m("B", "v1.2.0"), m("C", "v1.2.0")},
		m("B", "v1.2.0"): {m("D", "v1.3.0")},
		m("C", "v1.2.0"): {m("D", "v1.4.0")},
		m("D", "v1.3.0"): {m("E", "v1.2.0")},
		m("D", "v1.4.0"): {m("E", "v1.2.0")},
	}
	got, err := mvs.BuildList(context.Background(), m("A", "v1.0.0"), g, mvs.SemVer{})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[A@v1.0.0 B@v1.2.0 C@v1.2.0 D@v1.4.0 E@v1.2.0]" {
		t.Fatalf("got %v", got)
	}
}

func TestSemVerOrdering(t *testing.T) {
	c := mvs.SemVer{}
	if c.Compare("v1.10.0", "v1.9.9") != 1 || c.Compare("v2.0.0-rc.1", "v2.0.0") != -1 || c.Compare("1.2.3", "v1.2.3") != 0 {
		t.Fatal("semver ordering")
	}
}

// ExampleBuildList checks that a patched transitive dependency is selected
// before a CVE ticket is closed.
func ExampleBuildList() {
	g := mvs.MapReqs{
		m("example.com/app", ""):                      {m("github.com/lib/a", "v1.4.0"), m("github.com/klauspost/compress", "v1.20.2")},
		m("github.com/lib/a", "v1.4.0"):               {m("github.com/klauspost/compress", "v1.18.0")},
		m("github.com/klauspost/compress", "v1.20.2"): nil,
	}
	list, _ := mvs.BuildList(context.Background(), m("example.com/app", ""), g, mvs.SemVer{})
	for _, mod := range list[1:] {
		fmt.Println(mod)
	}
	// Output:
	// github.com/klauspost/compress@v1.20.2
	// github.com/lib/a@v1.4.0
}
