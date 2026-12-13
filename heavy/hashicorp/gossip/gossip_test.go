package gossip_test

import (
	"errors"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/heavy/hashicorp/gossip"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/swim"
)

func TestRefusesUnencryptedGossip(t *testing.T) {
	for _, key := range [][]byte{nil, []byte("too-short")} {
		if _, err := gossip.New(gossip.Config{Name: "n1", Key: key}); !errors.Is(err, swim.ErrKeyLength) {
			t.Fatalf("key %q: got %v", key, err)
		}
	}
}
