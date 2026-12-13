package totp_test

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/totp"
)

// RFC 6238 Appendix B test vectors (SHA-1, 8 digits, T0=0, X=30).
func TestRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59:         "94287082",
		1111111109: "07081804",
		1234567890: "89005924",
		2000000000: "69279037",
	} {
		if got := totp.HOTP(sha1.New, secret, uint64(unix)/30, 8); got != want {
			t.Errorf("T=%d got %s want %s", unix, got, want)
		}
	}
}

func TestSkewAndReplay(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFake(time.Unix(1_700_000_000, 0))
	v, err := totp.NewValidator(totp.Config{Skew: 1}, clk, totp.NewMemoryReplayStore())
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("enrolment-secret-20b")
	code := v.Code(secret)
	clk.Advance(30 * time.Second) // one step of drift: still valid
	if ok, err := v.Validate(ctx, "alice", secret, code); !ok || err != nil {
		t.Fatalf("drifted code rejected: %v", err)
	}
	if _, err := v.Validate(ctx, "alice", secret, code); !errors.Is(err, totp.ErrReplay) {
		t.Fatalf("replayed code must fail with ErrReplay, got %v", err)
	}
	clk.Advance(90 * time.Second)
	if ok, _ := v.Validate(ctx, "alice", secret, code); ok {
		t.Fatal("stale code accepted")
	}
}

// ExampleValidator is the MFA step of a login handler.
func ExampleValidator() {
	ctx := context.Background()
	clk := clock.NewFake(time.Unix(1_700_000_000, 0)) // clock.System{} in production
	mfa, _ := totp.NewValidator(totp.Config{}, clk, totp.NewMemoryReplayStore())
	secret := []byte("per-user-secret-from-vault")

	submitted := mfa.Code(secret) // what the authenticator app shows
	ok, err := mfa.Validate(ctx, "alice@example.org", secret, submitted)
	fmt.Println(ok, err)
	_, err = mfa.Validate(ctx, "alice@example.org", secret, submitted) // phished and replayed
	fmt.Println(err)
	// Output:
	// true <nil>
	// totp: code already used
}
