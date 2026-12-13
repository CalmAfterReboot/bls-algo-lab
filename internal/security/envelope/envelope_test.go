package envelope_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/envelope"
)

func TestSealOpenRotateRetire(t *testing.T) {
	ctx := context.Background()
	kms, err := envelope.NewLocalKEK("kek-v1", bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := envelope.New(kms, rand.Reader)
	aad := []byte("tenant=a|obj=backup-0001")
	env, err := s.Seal(ctx, []byte("nightly backup"), aad)
	if err != nil {
		t.Fatal(err)
	}
	_ = kms.Rotate("kek-v2", bytes.Repeat([]byte{2}, 32))
	moved, err := s.Rewrap(ctx, env)
	if err != nil || moved.KEKID != "kek-v2" || !bytes.Equal(moved.Ciphertext, env.Ciphertext) {
		t.Fatalf("rewrap: %+v %v", moved.KEKID, err)
	}
	kms.Retire("kek-v1")
	if _, err := s.Open(ctx, env, aad); !errors.Is(err, envelope.ErrUnknownKEK) {
		t.Fatal("retired KEK must not unwrap")
	}
	pt, err := s.Open(ctx, moved, aad)
	if err != nil || string(pt) != "nightly backup" {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, moved, []byte("tenant=b|obj=backup-0001")); !errors.Is(err, envelope.ErrOpen) {
		t.Fatal("wrong context must fail")
	}
}

// ExampleSealer encrypts a backup object; only the wrapped DEK goes to the KMS.
func ExampleSealer() {
	ctx := context.Background()
	kms, _ := envelope.NewLocalKEK("kek-2026-11", bytes.Repeat([]byte{7}, 32)) // KMS adapter in production
	vault := envelope.New(kms, rand.Reader)
	env, _ := vault.Seal(ctx, []byte("pupil export.csv"), []byte("obj=exports/2026-11-25.csv"))
	fmt.Println(env.KEKID, len(env.WrappedDEK)) // 32-byte DEK + 28 bytes nonce/tag
	// Output: kek-2026-11 60
}
