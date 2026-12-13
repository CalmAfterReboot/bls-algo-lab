package raftnode_test

import (
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/heavy/hashicorp/raftnode"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/raftquorum"
)

// TestSatisfiesPorts is a compile-time check; a full test needs a raft
// cluster (raft.NewInmemTransport and in-memory stores) and is left to the
// integration suite.
func TestSatisfiesPorts(t *testing.T) {
	var n *raftnode.Node
	var _ raftquorum.Leadership = n
	var _ raftquorum.Applier = n
}
