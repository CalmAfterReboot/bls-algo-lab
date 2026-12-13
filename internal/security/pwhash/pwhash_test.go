package pwhash_test

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/pwhash"
)

// testKDF stands in for argon2.IDKey so the stdlib-only tests run anywhere.
// It mixes every parameter into the output so parameter changes are visible.
func testKDF(pw, salt []byte, t, m uint32, p uint8, l uint32) []byte {
	s := fmt.Sprintf("%s|%d|%d|%d", salt, t, m, p)
	k, _ := pbkdf2.Key(sha256.New, string(pw), []byte(s), 1, int(l))
	return k
}

func TestRoundTripAndRehash(t *testing.T) {
	ctx := context.Background()
	old, _ := pwhash.New(testKDF, pwhash.Params{Time: 1, MemoryKiB: 8 * 1024, Threads: 1, SaltLen: 16, KeyLen: 32}, rand.Reader, 4)
	enc, err := old.Hash(ctx, "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=8192,t=1,p=1$") {
		t.Fatalf("unexpected encoding %q", enc)
	}
	cur, _ := pwhash.New(testKDF, pwhash.OWASPMinimum(), rand.Reader, 4)
	ok, rehash, err := cur.Verify(ctx, "correct horse", enc)
	if err != nil || !ok || !rehash {
		t.Fatalf("ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	if ok, _, _ := cur.Verify(ctx, "wrong", enc); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestRejectsWeakParamsAndGarbage(t *testing.T) {
	if _, err := pwhash.New(testKDF, pwhash.Params{Time: 1, MemoryKiB: 4, Threads: 1, SaltLen: 8, KeyLen: 32}, rand.Reader, 1); !errors.Is(err, pwhash.ErrConfig) {
		t.Fatal("weak params must be rejected")
	}
	h, _ := pwhash.New(testKDF, pwhash.OWASPMinimum(), rand.Reader, 1)
	if _, _, err := h.Verify(context.Background(), "x", "$2y$10$bcrypt"); !errors.Is(err, pwhash.ErrFormat) {
		t.Fatal("foreign format must be rejected")
	}
}

func TestSemaphoreHonoursContext(t *testing.T) {
	started, block := make(chan struct{}), make(chan struct{})
	slow := func(pw, salt []byte, t, m uint32, p uint8, l uint32) []byte {
		started <- struct{}{}
		<-block
		return make([]byte, l)
	}
	h, _ := pwhash.New(slow, pwhash.OWASPMinimum(), rand.Reader, 1)
	go func() { _, _ = h.Hash(context.Background(), "a") }()
	<-started // the only slot is now held
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.Hash(ctx, "b"); !errors.Is(err, context.Canceled) {
		t.Fatalf("queued hash must honour ctx, got %v", err)
	}
	close(block)
}

// ExampleHasher shows a login flow that upgrades old hashes transparently.
func ExampleHasher() {
	ctx := context.Background()
	hasher, _ := pwhash.New(testKDF /* xargon2.KDF() in production */, pwhash.OWASPMinimum(), rand.Reader, 8)

	stored, _ := hasher.Hash(ctx, "s3cret-passphrase")
	ok, needsRehash, _ := hasher.Verify(ctx, "s3cret-passphrase", stored)
	if ok && needsRehash {
		stored, _ = hasher.Hash(ctx, "s3cret-passphrase") // save the new hash
	}
	fmt.Println(ok, strings.SplitN(stored, "$", 5)[3])
	// Output: true m=19456,t=2,p=1
}
