// Package swrr implements nginx's smooth weighted round-robin balancer.
//
// Each pick adds every peer's weight to its current score, chooses the peer
// with the highest score (first wins ties) and subtracts the total weight from
// the winner. Over one cycle every peer is chosen exactly weight times, and
// heavy peers are interleaved rather than receiving back-to-back bursts.
// Weights 5/2/1 yield a, b, a, a, c, a, b, a.
//
// The balancer must be long-lived: creating one per request resets the
// scores and degenerates into always picking the heaviest peer (a draft bug).
// Upstream github.com/smallnest/weighted is not generic and documents itself
// as not goroutine-safe, so this in-repo version is the recommended one.
package swrr

import "sync"

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports invalid peers or weights.
const ErrConfig = Error("swrr: need at least one peer, all weights > 0")

// Peer is one backend and its weight.
type Peer[T any] struct {
	Item   T
	Weight int
}

type state[T any] struct {
	Peer[T]
	current int
}

// Balancer is a goroutine-safe smooth weighted round-robin.
type Balancer[T any] struct {
	mu    sync.Mutex
	peers []state[T]
	total int
}

// New validates peers.
func New[T any](peers []Peer[T]) (*Balancer[T], error) {
	if len(peers) == 0 {
		return nil, ErrConfig
	}
	b := &Balancer[T]{peers: make([]state[T], len(peers))}
	for i, p := range peers {
		if p.Weight <= 0 {
			return nil, ErrConfig
		}
		b.peers[i] = state[T]{Peer: p}
		b.total += p.Weight
	}
	return b, nil
}

// Next returns the next peer.
func (b *Balancer[T]) Next() T {
	b.mu.Lock()
	defer b.mu.Unlock()
	best := 0
	for i := range b.peers {
		b.peers[i].current += b.peers[i].Weight
		if b.peers[i].current > b.peers[best].current {
			best = i
		}
	}
	b.peers[best].current -= b.total
	return b.peers[best].Item
}

// Reset clears scores (after a weight change, for instance).
func (b *Balancer[T]) Reset() {
	b.mu.Lock()
	for i := range b.peers {
		b.peers[i].current = 0
	}
	b.mu.Unlock()
}
