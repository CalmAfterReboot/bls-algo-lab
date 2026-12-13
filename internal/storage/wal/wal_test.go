package wal_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/wal"
)

func TestCrashRecoveryTruncatesTornTail(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	l, err := wal.Open(dir, wal.Options{SyncEveryWrite: true})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if _, err := l.Append(ctx, fmt.Appendf(nil, "event-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	_ = l.Close()
	seg, _ := filepath.Glob(filepath.Join(dir, "*.wal"))
	f, _ := os.OpenFile(seg[0], os.O_WRONLY|os.O_APPEND, 0o600)
	_, _ = f.Write([]byte{0x20, 0, 0, 0, 1, 2}) // half a header: power cut mid-write
	_ = f.Close()

	l2, err := wal.Open(dir, wal.Options{SyncEveryWrite: true})
	if err != nil {
		t.Fatal(err)
	}
	idx, _ := l2.Append(ctx, []byte("after-crash"))
	if idx != 4 {
		t.Fatalf("next index %d want 4", idx)
	}
	var got []string
	_ = l2.Replay(ctx, 1, func(i uint64, p []byte) error { got = append(got, fmt.Sprintf("%d:%s", i, p)); return nil })
	if len(got) != 4 || got[3] != "4:after-crash" {
		t.Fatalf("replay %v", got)
	}
	_ = l2.Close()
}

func TestSegmentsRollAndTruncate(t *testing.T) {
	ctx := context.Background()
	l, _ := wal.Open(t.TempDir(), wal.Options{SegmentBytes: 64})
	for range 20 {
		_, _ = l.Append(ctx, make([]byte, 24)) // 32 bytes per record: 2 per segment
	}
	if l.Segments() != 10 {
		t.Fatalf("segments %d", l.Segments())
	}
	_ = l.TruncateBefore(15) // checkpoint covers 1..14
	if l.Segments() != 3 {
		t.Fatalf("after truncate %d", l.Segments())
	}
	n := 0
	_ = l.Replay(ctx, 15, func(uint64, []byte) error { n++; return nil })
	if n != 6 {
		t.Fatalf("records from 15: %d", n)
	}
	_ = l.Close()
}

// ExampleLog is the durability layer of a state machine: log first, apply
// second, replay on start-up.
func ExampleLog() {
	ctx := context.Background()
	dir, _ := os.MkdirTemp("", "wal-example")
	defer os.RemoveAll(dir)

	log, _ := wal.Open(dir, wal.Options{SyncEveryWrite: true}) // or tidwallwal.Open(...)
	state := map[string]string{}
	apply := func(p []byte) { state[string(p[:3])] = string(p[4:]) }
	for _, cmd := range []string{"vip=10.0.0.10", "dns=10.0.0.53"} {
		_, _ = log.Append(ctx, []byte(cmd))
		apply([]byte(cmd))
	}
	_ = log.Close()

	restarted := map[string]string{}
	log, _ = wal.Open(dir, wal.Options{})
	_ = log.Replay(ctx, 1, func(_ uint64, p []byte) error { restarted[string(p[:3])] = string(p[4:]); return nil })
	fmt.Println(restarted["vip"], restarted["dns"])
	_ = log.Close()
	// Output: 10.0.0.10 10.0.0.53
}
