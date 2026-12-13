package erasure_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/erasure"
)

func TestAnySingleLossRecovers(t *testing.T) {
	data := []byte("backup chunk 0042: pupil records for the north site, encrypted")
	var c erasure.Coder
	c, _ = erasure.NewXORParity(4)
	shards, _ := c.Split(data)
	if err := c.Encode(shards); err != nil {
		t.Fatal(err)
	}
	for lost := range shards {
		s := make([][]byte, len(shards))
		copy(s, shards)
		s[lost] = nil
		if err := c.Reconstruct(s); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		_ = c.Join(&out, s, len(data))
		if !bytes.Equal(out.Bytes(), data) {
			t.Fatalf("lost shard %d not recovered", lost)
		}
	}
	two := make([][]byte, len(shards))
	copy(two, shards)
	two[0], two[1] = nil, nil
	if err := c.Reconstruct(two); !errors.Is(err, erasure.ErrTooFewShards) {
		t.Fatal("two losses exceed single parity")
	}
}

// ExampleXORParity spreads a backup across five disks that tolerate one failure.
func ExampleXORParity() {
	coder, _ := erasure.NewXORParity(4) // reedsolomon.New(10, 4) for 4-failure tolerance
	shards, _ := coder.Split([]byte("2026-11-25 nightly snapshot"))
	_ = coder.Encode(shards)
	shards[2] = nil // disk 3 died
	_ = coder.Reconstruct(shards)
	var out bytes.Buffer
	_ = coder.Join(&out, shards, 27)
	fmt.Println(out.String())
	// Output: 2026-11-25 nightly snapshot
}
