// Package etcdlock implements fencedlock.Locker on etcd, using the lock
// key's CreateRevision as the fencing token.
//
// etcd's revision is a cluster-wide counter that only goes up, so the
// revision at which a holder created its lock key is a valid fencing token:
// a later holder always has a larger one. Better still, etcd can do the fence
// check itself. Guard.Put writes only if the lock key still has the holder's
// CreateRevision (Mutex.IsOwner), in the same transaction as the write. A
// paused or partitioned ex-holder whose lease expired therefore cannot
// write, even if it never noticed it lost the lock.
//
// Verified against go.etcd.io/etcd/client/v3 v3.7.4 (tag client/v3.7.4)
// source: concurrency/session.go:41 NewSession(client, opts...) and :128
// WithTTL(ttl int); concurrency/mutex.go:45 NewMutex(s *Session, pfx string),
// :52 TryLock(ctx) error (returns :30 ErrLocked when held), :134
// Unlock(ctx), :152 IsOwner() v3.Cmp (CreateRevision(myKey) == myRev), :156
// Key() string; kv.go:53 Get and :78 Txn(ctx) Txn; op.go:301 OpPut.
//
// Do not pass a request-scoped context with concurrency.WithContext: per
// session.go:147-151, the session's keep-alive runs on that context, so the lease
// would die with the request.
package etcdlock

import (
	"context"
	"errors"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/fencedlock"
)

// Locker grants etcd-backed leases under Prefix.
type Locker struct {
	cli    *clientv3.Client
	prefix string
	ttl    int // seconds
}

// New returns a Locker. ttl is the lease TTL in seconds (minimum 5).
func New(cli *clientv3.Client, prefix string, ttl int) *Locker {
	return &Locker{cli: cli, prefix: prefix, ttl: max(ttl, 5)}
}

// Lease is a held etcd lock.
type Lease struct {
	cli   *clientv3.Client
	s     *concurrency.Session
	m     *concurrency.Mutex
	token int64
}

// TryAcquire implements fencedlock.Locker. It never blocks on a held lock.
func (l *Locker) TryAcquire(ctx context.Context, name string) (fencedlock.Lease, error) {
	s, err := concurrency.NewSession(l.cli, concurrency.WithTTL(l.ttl))
	if err != nil {
		return nil, err
	}
	m := concurrency.NewMutex(s, l.prefix+name)
	if err := m.TryLock(ctx); err != nil {
		_ = s.Close()
		if errors.Is(err, concurrency.ErrLocked) {
			return nil, fencedlock.ErrHeld
		}
		return nil, err
	}
	resp, err := l.cli.Get(ctx, m.Key())
	if err != nil || len(resp.Kvs) == 0 {
		_ = m.Unlock(ctx)
		_ = s.Close()
		if err == nil {
			err = fencedlock.ErrStaleToken // key vanished: lease already expired
		}
		return nil, err
	}
	return &Lease{cli: l.cli, s: s, m: m, token: resp.Kvs[0].CreateRevision}, nil
}

// Token implements fencedlock.Lease.
func (le *Lease) Token() int64 { return le.token }

// Lost is closed when the session's lease expires or is revoked.
func (le *Lease) Lost() <-chan struct{} { return le.s.Done() }

// Release implements fencedlock.Lease.
func (le *Lease) Release(ctx context.Context) error {
	return errors.Join(le.m.Unlock(ctx), le.s.Close())
}

// Put writes key=val only while this lease still owns the lock.
func (le *Lease) Put(ctx context.Context, key, val string) error {
	resp, err := le.cli.Txn(ctx).If(le.m.IsOwner()).Then(clientv3.OpPut(key, val)).Commit()
	if err != nil {
		return err
	}
	if !resp.Succeeded {
		return fencedlock.ErrStaleToken
	}
	return nil
}
