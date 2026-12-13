package gorilla_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/gorilla"
)

func TestRoundTripAndRatio(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 2))
	e := gorilla.NewEncoder()
	ts0 := int64(1_764_000_000_000)
	var wantT []int64
	var wantV []float64
	v := 42.0
	for i := range 7200 { // 2 hours of 1 s scrapes with jitter and a flat gauge
		t := ts0 + int64(i)*1000 + int64(r.IntN(3)) - 1
		if i%60 == 0 {
			v += float64(r.IntN(5))
		}
		e.Append(t, v)
		wantT, wantV = append(wantT, t), append(wantV, v)
	}
	e.Append(ts0+1e12, math.Inf(1)) // huge gap and a special value
	wantT, wantV = append(wantT, ts0+1e12), append(wantV, math.Inf(1))
	chunk, n := e.Bytes()
	gotT, gotV, err := gorilla.Decode(chunk, n)
	if err != nil {
		t.Fatal(err)
	}
	for i := range wantT {
		if gotT[i] != wantT[i] || gotV[i] != wantV[i] {
			t.Fatalf("sample %d: got (%d,%v) want (%d,%v)", i, gotT[i], gotV[i], wantT[i], wantV[i])
		}
	}
	if per := float64(len(chunk)) / float64(n); per > 2 {
		t.Fatalf("%.2f bytes/sample (raw is 16)", per)
	}
	if _, _, err := gorilla.Decode(chunk[:len(chunk)/2], n); err == nil {
		t.Fatal("truncated chunk must fail")
	}
}

func FuzzRoundTrip(f *testing.F) {
	f.Add(int64(0), int64(15), 1.5, -2.25)
	f.Fuzz(func(t *testing.T, t0, step int64, a, b float64) {
		e := gorilla.NewEncoder()
		ts := []int64{t0, t0 + step, t0 + 2*step + 3}
		vs := []float64{a, b, a}
		for i := range ts {
			e.Append(ts[i], vs[i])
		}
		c, n := e.Bytes()
		gt, gv, err := gorilla.Decode(c, n)
		if err != nil {
			t.Fatal(err)
		}
		for i := range ts {
			if gt[i] != ts[i] || math.Float64bits(gv[i]) != math.Float64bits(vs[i]) {
				t.Fatalf("mismatch at %d", i)
			}
		}
	})
}

// ExampleEncoder compresses an hour of 15-second scrapes: a flat gauge costs
// about one bit per value, a steadily rising counter costs far more.
func ExampleEncoder() {
	gauge, counter := gorilla.NewEncoder(), gorilla.NewEncoder()
	for i := range 240 {
		ts := int64(i) * 15_000
		gauge.Append(ts, 1) // e.g. "interface up"
		counter.Append(ts, 1.2e9+float64(i)*3.5e6)
	}
	g, n := gauge.Bytes()
	c, _ := counter.Bytes()
	fmt.Printf("%d samples: gauge %d bytes, counter %d bytes (raw %d)\n", n, len(g), len(c), n*16)
	// Output: 240 samples: gauge 85 bytes, counter 847 bytes (raw 3840)
}
