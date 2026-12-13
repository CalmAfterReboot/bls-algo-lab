package raftquorum_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/raftquorum"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
)

func TestQuorumMaths(t *testing.T) {
	for n, want := range map[int][2]int{1: {1, 0}, 2: {2, 0}, 3: {2, 1}, 4: {3, 1}, 5: {3, 2}, 7: {4, 3}} {
		if raftquorum.Quorum(n) != want[0] || raftquorum.FaultTolerance(n) != want[1] {
			t.Errorf("n=%d quorum=%d tolerance=%d", n, raftquorum.Quorum(n), raftquorum.FaultTolerance(n))
		}
	}
	if err := raftquorum.ValidateVoters(2); !errors.Is(err, raftquorum.ErrClusterSize) {
		t.Fatal("2 voters must be rejected")
	}
	if err := raftquorum.ValidateVoters(5); err != nil {
		t.Fatal(err)
	}
}

func TestElectionTimeoutRange(t *testing.T) {
	r := randx.NewDeterministic(1)
	for range 1000 {
		d := raftquorum.ElectionTimeout(150*time.Millisecond, r)
		if d < 150*time.Millisecond || d >= 300*time.Millisecond {
			t.Fatalf("timeout %v", d)
		}
	}
}

type fakeNode struct {
	leader bool
	log    [][]byte
}

func (f *fakeNode) IsLeader() bool { return f.leader }
func (f *fakeNode) VerifyLeader(context.Context) error {
	if !f.leader {
		return errors.New("deposed")
	}
	return nil
}
func (f *fakeNode) Apply(_ context.Context, cmd []byte) error { f.log = append(f.log, cmd); return nil }

// ExampleGate is the write path of a config service replicated with Raft.
func ExampleGate() {
	follower := &fakeNode{leader: false} // hashicorp adapter in production
	leader := &fakeNode{leader: true}
	for _, n := range []*fakeNode{follower, leader} {
		err := raftquorum.NewGate(n, n).Write(context.Background(), []byte(`set vip 10.0.0.10`))
		fmt.Println(err)
	}
	// Output:
	// raftquorum: not the leader
	// <nil>
}
