package keyagree_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/keyagree"
)

func pair() (*keyagree.Identity, *keyagree.Identity, ed25519.PrivateKey) {
	apub, apriv, _ := ed25519.GenerateKey(rand.Reader)
	bpub, bpriv, _ := ed25519.GenerateKey(rand.Reader)
	_, mallory, _ := ed25519.GenerateKey(rand.Reader)
	agent := keyagree.NewIdentity("agent-17", apriv, map[string]ed25519.PublicKey{"controller": bpub})
	ctrl := keyagree.NewIdentity("controller", bpriv, map[string]ed25519.PublicKey{"agent-17": apub})
	return agent, ctrl, mallory
}

func TestKeysMatchAndMITMFails(t *testing.T) {
	agent, ctrl, mallory := pair()
	pa, ha, _ := agent.Start()
	pc, hc, _ := ctrl.Start()
	ka, err := pa.Finish(hc, true)
	if err != nil {
		t.Fatal(err)
	}
	kc, err := pc.Finish(ha, false)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ka.Send, kc.Recv) || !bytes.Equal(ka.Recv, kc.Send) || bytes.Equal(ka.Send, ka.Recv) {
		t.Fatal("directional keys must match pairwise and differ per direction")
	}
	// Mallory swaps in her own ephemeral key under the controller's name.
	mi := keyagree.NewIdentity("controller", mallory, nil)
	_, hm, _ := mi.Start()
	pa2, _, _ := agent.Start()
	if _, err := pa2.Finish(hm, true); !errors.Is(err, keyagree.ErrBadSignature) {
		t.Fatalf("MITM must be detected, got %v", err)
	}
}

// ExampleIdentity shows an endpoint agent opening an encrypted channel to its
// controller; the session keys feed aesgcm.New.
func ExampleIdentity() {
	agent, ctrl, _ := pair()
	pa, helloA, _ := agent.Start()
	pc, helloC, _ := ctrl.Start()
	ka, _ := pa.Finish(helloC, true)
	kc, _ := pc.Finish(helloA, false)
	fmt.Println(len(ka.Send), bytes.Equal(ka.Send, kc.Recv))
	// Output: 32 true
}
