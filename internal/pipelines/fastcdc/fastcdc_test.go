package fastcdc_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/fastcdc"
)

func chunks(t testing.TB, c *fastcdc.Chunker, data []byte) map[[32]byte]bool {
	set := map[[32]byte]bool{}
	total := 0
	err := c.Split(context.Background(), bytes.NewReader(data), func(ch []byte) error {
		set[sha256.Sum256(ch)] = true
		total += len(ch)
		return nil
	})
	if err != nil || total != len(data) {
		t.Fatalf("split err=%v total=%d len=%d", err, total, len(data))
	}
	return set
}

func fixed(data []byte, size int) map[[32]byte]bool {
	set := map[[32]byte]bool{}
	for i := 0; i < len(data); i += size {
		set[sha256.Sum256(data[i:min(i+size, len(data))])] = true
	}
	return set
}

func shared(a, b map[[32]byte]bool) float64 {
	n := 0
	for k := range b {
		if a[k] {
			n++
		}
	}
	return float64(n) / float64(len(b))
}

func TestInsertionKeepsDedup(t *testing.T) {
	c, err := fastcdc.New(2048, 8192, 65536, 1)
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(3, 4))
	disk := make([]byte, 4<<20)
	for i := range disk {
		disk[i] = byte(r.Uint32())
	}
	shifted := append(bytes.Repeat([]byte{0xEE}, 512), disk...) // new 512-byte header
	if s := shared(chunks(t, c, disk), chunks(t, c, shifted)); s < 0.95 {
		t.Fatalf("CDC shared only %.2f of chunks after a prepend", s)
	}
	if s := shared(fixed(disk, 8192), fixed(shifted, 8192)); s > 0.01 {
		t.Fatalf("fixed-size blocks unexpectedly shared %.2f", s)
	}
}

func TestSizesBounded(t *testing.T) {
	c, _ := fastcdc.New(256, 1024, 4096, 7)
	data := bytes.Repeat([]byte{0}, 100_000) // degenerate input: no natural cut points
	_ = c.Split(context.Background(), bytes.NewReader(data), func(ch []byte) error {
		if len(ch) > 4096 {
			t.Fatalf("chunk %d > max", len(ch))
		}
		return nil
	})
}

// ExampleChunker deduplicates two nightly backups of a file share.
func ExampleChunker() {
	c, _ := fastcdc.New(4096, 16384, 131072, 0x5EED)
	store := map[[32]byte][]byte{} // content-addressed chunk store
	r := rand.New(rand.NewPCG(1, 1))
	monday := make([]byte, 2<<20)
	for i := range monday {
		monday[i] = byte(r.Uint32())
	}
	tuesday := append(append([]byte{}, monday[:1<<20]...), append([]byte("edited paragraph"), monday[1<<20:]...)...)
	newChunks := func(data []byte) int {
		n := 0
		_ = c.Split(context.Background(), bytes.NewReader(data), func(ch []byte) error {
			k := sha256.Sum256(ch)
			if _, ok := store[k]; !ok {
				store[k] = append([]byte(nil), ch...)
				n++
			}
			return nil
		})
		return n
	}
	first := newChunks(monday)
	second := newChunks(tuesday)
	fmt.Println(first > 50, second <= 3)
	// Output: true true
}
