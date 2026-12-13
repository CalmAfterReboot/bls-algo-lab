// Package raftquorum holds the parts of Raft that application code must get
// right even when a library (hashicorp/raft, etcd) runs the protocol:
// quorum sizing, leader-only writes and randomised election timeouts.
//
// Raft elects a leader per term; the leader appends commands to its log and
// commits an entry once a majority (floor(n/2)+1) has stored it. Any two
// majorities overlap, so a committed entry survives any minority failure.
// That makes even sizes poor value: 2 nodes tolerate 0 failures like 1 node,
// but with twice the hardware to fail; 4 tolerate 1, the same as 3.
// Followers start an election when they hear nothing for a randomised
// timeout, which makes split votes rare. Disk fsync stalls longer than the
// timeout cause spurious elections, so size timeouts for p99 fsync latency.
// heavy/hashicorp implements Leadership and Applier with hashicorp/raft.
package raftquorum

import (
	"context"
	"fmt"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrNotLeader rejects writes on followers.
	ErrNotLeader = Error("raftquorum: not the leader")
	// ErrClusterSize rejects zero or even voter counts.
	ErrClusterSize = Error("raftquorum: use an odd number of voters (1, 3, 5, 7)")
)

// Quorum is the majority needed to commit or elect.
func Quorum(voters int) int { return voters/2 + 1 }

// FaultTolerance is how many voters may fail with the cluster still available.
func FaultTolerance(voters int) int { return (voters - 1) / 2 }

// ValidateVoters rejects sizes that add failure points without tolerance.
func ValidateVoters(voters int) error {
	if voters < 1 || voters%2 == 0 {
		return fmt.Errorf("%w: got %d (tolerates %d failures)", ErrClusterSize, voters, max(0, FaultTolerance(voters)))
	}
	return nil
}

// Rand supplies uniform int64s.
type Rand interface{ Int64N(n int64) int64 }

// ElectionTimeout returns a random duration in [base, 2·base).
func ElectionTimeout(base time.Duration, r Rand) time.Duration {
	return base + time.Duration(r.Int64N(int64(base)))
}

// Leadership reports and confirms leadership. VerifyLeader must contact a
// quorum, so a deposed leader cannot serve stale linearisable reads.
type Leadership interface {
	IsLeader() bool
	VerifyLeader(ctx context.Context) error
}

// Applier replicates a command through the log.
type Applier interface {
	Apply(ctx context.Context, cmd []byte) error
}

// Gate is the write/read path of a replicated service.
type Gate struct {
	lead  Leadership
	apply Applier
}

// NewGate wires the consensus implementation.
func NewGate(l Leadership, a Applier) *Gate { return &Gate{lead: l, apply: a} }

// Write applies cmd if this node leads; followers return ErrNotLeader so the
// caller can redirect.
func (g *Gate) Write(ctx context.Context, cmd []byte) error {
	if !g.lead.IsLeader() {
		return ErrNotLeader
	}
	if err := g.apply.Apply(ctx, cmd); err != nil {
		return fmt.Errorf("raftquorum: apply: %w", err)
	}
	return nil
}

// LinearisableRead runs read only after confirming leadership with a quorum.
func (g *Gate) LinearisableRead(ctx context.Context, read func() ([]byte, error)) ([]byte, error) {
	if err := g.lead.VerifyLeader(ctx); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotLeader, err)
	}
	return read()
}
