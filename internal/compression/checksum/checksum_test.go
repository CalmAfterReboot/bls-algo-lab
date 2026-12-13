package checksum_test

import (
	"errors"
	"fmt"
	"hash/crc32"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/checksum"
)

func TestCRC32CKnownValue(t *testing.T) {
	// The standard CRC check value for "123456789" with CRC-32C is 0xE3069283.
	if got := crc32.Checksum([]byte("123456789"), crc32.MakeTable(crc32.Castagnoli)); got != 0xE3069283 {
		t.Fatalf("got %#x", got)
	}
	f := checksum.NewFramer()
	frame := f.Seal([]byte("wal record"))
	frame[2] ^= 0x40 // single bit flip in transit or on disk
	if _, err := f.Open(frame); !errors.Is(err, checksum.ErrChecksum) {
		t.Fatal("corruption not detected")
	}
}

// ExampleFramer protects records written to a replication stream, and Shard
// spreads keys over consumers.
func ExampleFramer() {
	f := checksum.NewFramer()
	frame := f.Seal([]byte(`{"seq":991,"op":"put"}`))
	body, err := f.Open(frame)
	fmt.Println(string(body), err)
	fmt.Println(checksum.Shard(checksum.FNV64a{} /* xxhash.Hasher{} */, []byte("tenant-7"), 8) < 8)
	// Output:
	// {"seq":991,"op":"put"} <nil>
	// true
}

// FuzzOpen: corrupt frames must be rejected, never panic, and sealed
// payloads must always open.
func FuzzOpen(f *testing.F) {
	fr := checksum.NewFramer()
	f.Add(fr.Seal([]byte("record")))
	f.Add([]byte{0, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = fr.Open(b)
		p, err := fr.Open(fr.Seal(b))
		if err != nil || string(p) != string(b) {
			t.Fatalf("round trip failed: %v", err)
		}
	})
}
