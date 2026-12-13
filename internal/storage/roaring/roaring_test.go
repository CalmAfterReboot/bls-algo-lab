package roaring_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/roaring"
)

func TestAgainstMaps(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	a, b := roaring.New(), roaring.New()
	ma, mb := map[uint32]bool{}, map[uint32]bool{}
	for range 30_000 {
		x := uint32(r.IntN(200_000)) // dense chunk 0..2 -> bitmap containers
		a.Add(x)
		ma[x] = true
		y := uint32(r.IntN(1 << 31)) // sparse -> array containers
		b.Add(y)
		mb[y] = true
		if r.IntN(4) == 0 {
			a.Add(y)
			ma[y] = true
		}
	}
	and, or := roaring.And(a, b), roaring.Or(a, b)
	wantAnd, wantOr := 0, len(ma)
	for k := range mb {
		if ma[k] {
			wantAnd++
		} else {
			wantOr++
		}
	}
	if and.Cardinality() != wantAnd || or.Cardinality() != wantOr {
		t.Fatalf("and %d/%d or %d/%d", and.Cardinality(), wantAnd, or.Cardinality(), wantOr)
	}
	for k := range ma {
		if !a.Contains(k) || !or.Contains(k) {
			t.Fatalf("missing %d", k)
		}
	}
}

// ExampleAnd intersects SIEM tag indexes: alerts that are high severity AND
// from the production subnet.
func ExampleAnd() {
	highSev := roaring.Of(4, 8, 15, 16, 23, 42, 70_000)
	prodSubnet := roaring.Of(8, 15, 42, 99, 70_000) // or roaringv2.BitmapOf(...)
	both := roaring.And(highSev, prodSubnet)
	fmt.Println(both.Cardinality(), both.Contains(42), both.Contains(4))
	// Output: 4 true false
}
