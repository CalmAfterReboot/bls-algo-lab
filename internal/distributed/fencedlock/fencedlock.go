// Package fencedlock pairs lease-based locks with fencing tokens.
//
// A lease lock alone is unsafe: a holder can pause (GC, VM migration, network
// partition) past its lease, another worker acquires the lock, and the first
// one wakes up and writes stale state. The fix (Kleppmann, 2016) is a
// fencing token that increases with every grant; the storage layer remembers
// the highest token it has accepted per resource and rejects anything lower.
// etcd's docs say the token for an etcd lock is a revision number, and that
// the lock alone cannot protect external resources. heavy/etcd implements
// Locker with etcd's concurrency.Mutex, using the lock key's CreateRevision.
package fencedlock

import (
	"context"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrStaleToken rejects writes from a deposed holder.
	ErrStaleToken = Error("fencedlock: stale fencing token")
	// ErrHeld means another holder owns a live lease.
	ErrHeld = Error("fencedlock: lock held")
)

// Lease is a granted lock.
type Lease interface {
	Token() int64
	Release(ctx context.Context) error
}

// Locker grants leases. TryAcquire never blocks.
type Locker interface {
	TryAcquire(ctx context.Context, name string) (Lease, error)
}

// Clock is the time source.
type Clock interface{ Now() time.Time }

// MemoryLocker is a single-process Locker with TTL leases (for tests and
// single-node deployments).
type MemoryLocker struct {
	mu     sync.Mutex
	clock  Clock
	ttl    time.Duration
	next   int64
	owners map[string]memLease
}

type memLease struct {
	token   int64
	expires time.Time
}

// NewMemoryLocker returns a locker issuing leases of ttl.
func NewMemoryLocker(c Clock, ttl time.Duration) *MemoryLocker {
	return &MemoryLocker{clock: c, ttl: ttl, owners: map[string]memLease{}}
}

type lease struct {
	l     *MemoryLocker
	name  string
	token int64
}

func (s *lease) Token() int64 { return s.token }

func (s *lease) Release(context.Context) error {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	if cur, ok := s.l.owners[s.name]; ok && cur.token == s.token {
		delete(s.l.owners, s.name)
	}
	return nil
}

// TryAcquire implements Locker.
func (m *MemoryLocker) TryAcquire(ctx context.Context, name string) (Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock.Now()
	if cur, ok := m.owners[name]; ok && now.Before(cur.expires) {
		return nil, ErrHeld
	}
	m.next++
	m.owners[name] = memLease{token: m.next, expires: now.Add(m.ttl)}
	return &lease{l: m, name: name, token: m.next}, nil
}

// Store is the protected resource: it enforces monotonic tokens.
type Store struct {
	mu      sync.Mutex
	highest map[string]int64
	data    map[string][]byte
}

// NewStore returns an empty fenced store.
func NewStore() *Store { return &Store{highest: map[string]int64{}, data: map[string][]byte{}} }

// Write stores data if token is at least the highest seen for resource.
func (s *Store) Write(ctx context.Context, resource string, token int64, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if token < s.highest[resource] {
		return ErrStaleToken
	}
	s.highest[resource] = token
	s.data[resource] = append([]byte(nil), data...)
	return nil
}

// Read returns the current data.
func (s *Store) Read(resource string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.data[resource]...)
}
