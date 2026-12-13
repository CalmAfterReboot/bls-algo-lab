// Package pquernaotp validates codes with github.com/pquerna/otp while keeping
// this repository's replay protection.
//
// Verified against pquerna/otp v1.5.0 source: totp/totp.go:101
// ValidateCustom(passcode string, secret string, t time.Time, opts ValidateOpts) (bool, error);
// ValidateOpts{Period uint; Skew uint; Digits otp.Digits; Algorithm otp.Algorithm};
// otp.go AlgorithmSHA1 and DigitsSix. The secret is base32 here (the
// otpauth:// format). ValidateCustom does not report which time step matched,
// so replay protection keys on the current step: a code accepted once in a
// step is rejected for the rest of that step and the skew window.
package pquernaotp

import (
	"context"
	"fmt"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	core "github.com/CalmAfterReboot/bls-algo-lab/internal/security/totp"
)

// Validator wraps pquerna/otp.
type Validator struct {
	clock core.Clock
	store core.ReplayStore
	skew  uint
}

// New wires the clock and replay store.
func New(c core.Clock, s core.ReplayStore, skew uint) *Validator {
	return &Validator{clock: c, store: s, skew: skew}
}

// Validate checks a 6-digit SHA-1 code against a base32 secret.
func (v *Validator) Validate(ctx context.Context, account, base32Secret, code string) (bool, error) {
	now := v.clock.Now()
	ok, err := totp.ValidateCustom(code, base32Secret, now.UTC(), totp.ValidateOpts{
		Period: 30, Skew: v.skew, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil || !ok {
		return false, err
	}
	// Conservative: once any code is accepted in step s, every code <= s is
	// refused, so a user may occasionally wait for the next code.
	step := uint64(now.Unix() / int64(30*time.Second/time.Second))
	fresh, err := v.store.Accept(ctx, account, step)
	if err != nil {
		return false, fmt.Errorf("pquernaotp: replay store: %w", err)
	}
	if !fresh {
		return false, core.ErrReplay
	}
	return true, nil
}
