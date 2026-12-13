// Package spkipin pins TLS peers by the SHA-256 of their SubjectPublicKeyInfo
// on top of normal X.509 chain validation.
//
// Normal validation trusts any of the hundreds of roots in the OS store, so a
// mis-issued or interception certificate passes. Pinning additionally
// requires a known public key somewhere in the verified chain. Pin the SPKI
// (or an intermediate), not the leaf certificate, and always ship a backup
// pin: automated renewal rotates leaf certificates and would otherwise cause
// a self-inflicted outage. VerifyConnection runs after normal verification
// and on resumed sessions too (crypto/tls docs), so pins cannot be bypassed by
// session resumption.
package spkipin

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrNeedBackupPin enforces at least two distinct pins.
	ErrNeedBackupPin = Error("spkipin: configure a primary and a backup pin")
	// ErrPinMismatch aborts the handshake.
	ErrPinMismatch = Error("spkipin: no certificate in the chain matches a pin")
	// ErrBadPin reports a pin that is not base64 SHA-256.
	ErrBadPin = Error("spkipin: pin must be base64 of a 32-byte SHA-256")
)

// Pin returns the base64 SHA-256 of cert's SPKI (the HPKP pin-sha256 format).
func Pin(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:])
}

// ClientConfig clones base and adds pin enforcement and TLS 1.3 minimum.
func ClientConfig(base *tls.Config, pins []string) (*tls.Config, error) {
	set := map[[32]byte]bool{}
	for _, p := range pins {
		raw, err := base64.StdEncoding.DecodeString(p)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("%w: %q", ErrBadPin, p)
		}
		set[[32]byte(raw)] = true
	}
	if len(set) < 2 {
		return nil, ErrNeedBackupPin
	}
	var cfg *tls.Config
	if base != nil {
		cfg = base.Clone()
	} else {
		cfg = &tls.Config{}
	}
	cfg.MinVersion = tls.VersionTLS13
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		for _, chain := range cs.VerifiedChains {
			for _, c := range chain {
				got := sha256.Sum256(c.RawSubjectPublicKeyInfo)
				for want := range set {
					if subtle.ConstantTimeCompare(got[:], want[:]) == 1 {
						return nil
					}
				}
			}
		}
		return ErrPinMismatch
	}
	return cfg, nil
}
