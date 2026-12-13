// Package raftnode adapts a hashicorp/raft node to the raftquorum.Leadership
// and raftquorum.Applier ports, so that raftquorum.Gate can front a real
// replicated log.
//
// Verified against github.com/hashicorp/raft v1.8.0 source: api.go:1150
// State() RaftState; state.go:23 Leader; api.go:931 VerifyLeader() Future;
// api.go:867 Apply(cmd []byte, timeout time.Duration) ApplyFuture;
// future.go:22 Future.Error() error (blocks until done) and :44
// ApplyFuture.Response() interface{} (what the FSM's Apply returned);
// api.go:40 ErrNotLeader.
//
// raft futures do not take a context. The adapter waits in a goroutine and
// returns when ctx is done; Apply is also given ctx's deadline as its own
// timeout, so the abandoned goroutine ends when raft gives up. VerifyLeader
// has no timeout of its own, so its goroutine lives until raft answers
// (quorum reached, or leadership lost).
package raftnode

import (
	"context"
	"time"

	"github.com/hashicorp/raft"
)

// Node wraps a *raft.Raft.
type Node struct {
	r              *raft.Raft
	defaultTimeout time.Duration
}

// New wraps r. defaultTimeout is used when ctx has no deadline.
func New(r *raft.Raft, defaultTimeout time.Duration) *Node {
	if defaultTimeout <= 0 {
		defaultTimeout = 5 * time.Second
	}
	return &Node{r: r, defaultTimeout: defaultTimeout}
}

// IsLeader implements raftquorum.Leadership. It is a local, possibly stale
// view: use VerifyLeader before serving a linearisable read.
func (n *Node) IsLeader() bool { return n.r.State() == raft.Leader }

// VerifyLeader implements raftquorum.Leadership by contacting a quorum.
func (n *Node) VerifyLeader(ctx context.Context) error { return wait(ctx, n.r.VerifyLeader()) }

// Apply implements raftquorum.Applier. It returns once the command is
// committed and applied to this node's FSM, or the FSM's error.
func (n *Node) Apply(ctx context.Context, cmd []byte) error {
	timeout := n.defaultTimeout
	if dl, ok := ctx.Deadline(); ok {
		timeout = time.Until(dl)
	}
	f := n.r.Apply(cmd, timeout)
	if err := wait(ctx, f); err != nil {
		return err
	}
	if err, ok := f.Response().(error); ok {
		return err
	}
	return nil
}

func wait(ctx context.Context, f raft.Future) error {
	done := make(chan error, 1)
	go func() { done <- f.Error() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
