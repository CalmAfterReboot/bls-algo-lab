package signing_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/signing"
)

func TestSignVerifyTamper(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	a, err := signing.NewAttestor(priv)
	if err != nil {
		t.Fatal(err)
	}
	att, _ := a.Attest("ghcr.io/org/api", "sha256:aa")
	v := signing.NewVerifier(pub)
	if err := v.Verify(att); err != nil {
		t.Fatal(err)
	}
	att.Digest = "sha256:bb"
	if err := v.Verify(att); !errors.Is(err, signing.ErrBadSignature) {
		t.Fatal("swapped digest must fail")
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if err := signing.NewVerifier(other).Verify(att); !errors.Is(err, signing.ErrUntrusted) {
		t.Fatal("unknown key must be untrusted")
	}
}

func TestDeterministic(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	a, _ := signing.NewAttestor(priv)
	x, _ := a.Attest("s", "d")
	y, _ := a.Attest("s", "d")
	if string(x.Signature) != string(y.Signature) {
		t.Fatal("Ed25519 signatures are deterministic")
	}
}

// ExampleAttestor is the release step of a CI pipeline; the deploy gate holds
// only the public key.
func ExampleAttestor() {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader) // KMS-backed crypto.Signer in production
	ci, _ := signing.NewAttestor(priv)
	gate := signing.NewVerifier(pub)

	att, _ := ci.Attest("registry.local/web", "sha256:3f1c...")
	fmt.Println(gate.Verify(att), len(att.Signature))
	// Output: <nil> 64
}
