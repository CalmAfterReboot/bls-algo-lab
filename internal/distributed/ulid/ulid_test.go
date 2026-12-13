package ulid_test

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/ulid"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestEncodingBounds(t *testing.T) {
	var zero, maxID ulid.ID
	for i := range maxID {
		maxID[i] = 0xFF
	}
	if zero.String() != "00000000000000000000000000" || maxID.String() != "7ZZZZZZZZZZZZZZZZZZZZZZZZZ" {
		t.Fatalf("%s %s", zero, maxID)
	}
	if _, err := ulid.Parse("8ZZZZZZZZZZZZZZZZZZZZZZZZZ"); err == nil {
		t.Fatal("overflowing first character must be rejected")
	}
}

func TestMonotonicAndSortable(t *testing.T) {
	clk := clock.NewFake(time.UnixMilli(1_700_000_000_123))
	g := ulid.NewGenerator(clk, rand.Reader)
	prev, _ := g.New()
	for i := range 1000 {
		if i%100 == 0 {
			clk.Advance(time.Millisecond)
		}
		if i == 500 {
			clk.Advance(-10 * time.Millisecond) // clock steps back
		}
		id, err := g.New()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Compare(id[:], prev[:]) <= 0 || id.String() <= prev.String() {
			t.Fatalf("not increasing at %d: %s <= %s", i, id, prev)
		}
		back, err := ulid.Parse(id.String())
		if err != nil || back != id {
			t.Fatalf("round trip %s: %v", id, err)
		}
		prev = id
	}
	if prev.Time().Before(time.UnixMilli(1_700_000_000_123)) {
		t.Fatal("timestamp lost")
	}
}

// ExampleGenerator issues incident IDs that sort chronologically.
func ExampleGenerator() {
	clk := clock.NewFake(time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC))
	ids := ulid.NewGenerator(clk, rand.Reader) // or oklog.New(clock.System{})
	a, _ := ids.New()
	clk.Advance(time.Second)
	b, _ := ids.New()
	fmt.Println(len(a.String()), a.String() < b.String(), b.Time().Format(time.RFC3339))
	// Output: 26 true 2026-11-25T09:00:01Z
}
