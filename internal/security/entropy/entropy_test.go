package entropy_test

import (
	"crypto/rand"
	"fmt"
	"math"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/entropy"
)

func TestShannonBounds(t *testing.T) {
	if h := entropy.Shannon([]byte("aaaaaaaa")); h != 0 {
		t.Fatalf("constant input: %v", h)
	}
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	if h := entropy.Shannon(all); math.Abs(h-8) > 1e-9 {
		t.Fatalf("uniform bytes: %v", h)
	}
	r := make([]byte, 1<<16)
	_, _ = rand.Read(r)
	if h := entropy.Shannon(r); h < 7.9 {
		t.Fatalf("random bytes should be near 8, got %v", h)
	}
}

func TestScannerIgnoresBenign(t *testing.T) {
	s, err := entropy.NewScanner(entropy.Config{})
	if err != nil {
		t.Fatal(err)
	}
	text := `request_id=3f2504e0-4f89-11d3-9a0c-0305e82c3301 note=the_quick_brown_fox_jumps`
	if f := s.Scan(text); len(f) != 0 {
		t.Fatalf("false positives: %v", f)
	}
}

// ExampleScanner is a pre-commit hook over a changed config line.
func ExampleScanner() {
	s, _ := entropy.NewScanner(entropy.Config{})
	line := `export STORAGE_KEY="q8Z3vX1pL0mN9bR7tY2wK4sD6fH5jG3c"`
	for _, f := range s.Scan(line) {
		fmt.Printf("possible secret %q (%.2f bits/char)\n", f.Token, f.Entropy)
	}
	// Output: possible secret "q8Z3vX1pL0mN9bR7tY2wK4sD6fH5jG3c" (4.94 bits/char)
}
