package swrr_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/swrr"
)

func TestSequenceMatchesNginx(t *testing.T) {
	b, err := swrr.New([]swrr.Peer[string]{{Item: "a", Weight: 5}, {Item: "b", Weight: 2}, {Item: "c", Weight: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for range 8 {
		got = append(got, b.Next())
	}
	want := []string{"a", "b", "a", "a", "c", "a", "b", "a"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestProportionsOverManyCycles(t *testing.T) {
	b, _ := swrr.New([]swrr.Peer[int]{{Item: 0, Weight: 3}, {Item: 1, Weight: 1}})
	counts := [2]int{}
	for range 4000 {
		counts[b.Next()]++
	}
	if counts != [2]int{3000, 1000} {
		t.Fatalf("counts %v", counts)
	}
}

func TestRejectsBadWeights(t *testing.T) {
	if _, err := swrr.New([]swrr.Peer[string]{{Item: "x", Weight: 0}}); err == nil {
		t.Fatal("zero weight must be rejected")
	}
}

// ExampleBalancer is a long-lived balancer owned by a reverse proxy; requests
// share it rather than building one per call.
func ExampleBalancer() {
	type upstream struct{ addr string }
	lb, _ := swrr.New([]swrr.Peer[upstream]{
		{Item: upstream{"10.0.0.11:8443"}, Weight: 9}, // stable
		{Item: upstream{"10.0.0.99:8443"}, Weight: 1}, // 10% canary
	})
	canary := 0
	for range 100 {
		if lb.Next().addr == "10.0.0.99:8443" {
			canary++
		}
	}
	fmt.Println("canary share:", canary, "%")
	// Output: canary share: 10 %
}
