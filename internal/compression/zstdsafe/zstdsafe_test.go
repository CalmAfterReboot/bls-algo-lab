package zstdsafe_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/zstdsafe"
)

func gz(r io.Reader) (io.ReadCloser, error) { return gzip.NewReader(r) }

func bomb(t testing.TB, size int) []byte {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	zero := make([]byte, 1<<20)
	for written := 0; written < size; written += len(zero) {
		_, _ = w.Write(zero)
	}
	_ = w.Close()
	return b.Bytes()
}

func TestBombIsStopped(t *testing.T) {
	payload := bomb(t, 64<<20) // 64 MiB of zeros in roughly 64 KiB
	d := zstdsafe.New(gz, zstdsafe.Limits{MaxOutput: 8 << 20})
	n, err := d.Decompress(context.Background(), bytes.NewReader(payload), io.Discard)
	if !errors.Is(err, zstdsafe.ErrTooLarge) || n > 8<<20+32<<10 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	d2 := zstdsafe.New(gz, zstdsafe.Limits{MaxOutput: 1 << 40, MaxRatio: 100})
	if _, err := d2.Decompress(context.Background(), bytes.NewReader(payload), io.Discard); !errors.Is(err, zstdsafe.ErrRatio) {
		t.Fatalf("ratio guard: %v", err)
	}
}

// ExampleDecompressor is a log-upload endpoint accepting compressed bundles.
func ExampleDecompressor() {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, _ = w.Write([]byte("Nov 25 09:00:01 fw01 deny src=203.0.113.9\n"))
	_ = w.Close()

	d := zstdsafe.New(gz /* klauspostzstd.Factory() for .zst */, zstdsafe.Limits{MaxOutput: 256 << 20, MaxRatio: 200})
	var out bytes.Buffer
	n, err := d.Decompress(context.Background(), &buf, &out)
	fmt.Println(n, err)
	// Output: 42 <nil>
}
