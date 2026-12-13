package etcdlock_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/CalmAfterReboot/bls-algo-lab/heavy/etcd"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/fencedlock"
)

// TestAgainstLiveEtcd needs a disposable single-node etcd (homelab or a
// throwaway container; no image tag is pinned here because none was verified)
// and ETCD_ENDPOINTS=host:2379. It is skipped otherwise.
// Use a lab instance only: the test writes under /sysalgo-test/.
func TestAgainstLiveEtcd(t *testing.T) {
	eps := os.Getenv("ETCD_ENDPOINTS")
	if eps == "" {
		t.Skip("ETCD_ENDPOINTS not set")
	}
	cli, err := clientv3.New(clientv3.Config{Endpoints: strings.Split(eps, ","), DialTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var l fencedlock.Locker = etcdlock.New(cli, "/sysalgo-test/locks/", 5)
	a, err := l.TryAcquire(ctx, "dhcp-failover")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.TryAcquire(ctx, "dhcp-failover"); !errors.Is(err, fencedlock.ErrHeld) {
		t.Fatalf("second acquire: %v", err)
	}
	if err := a.(*etcdlock.Lease).Put(ctx, "/sysalgo-test/leader", "node-a"); err != nil {
		t.Fatal(err)
	}
	if err := a.Release(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := l.TryAcquire(ctx, "dhcp-failover")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release(ctx)
	if b.Token() <= a.Token() {
		t.Fatalf("tokens not increasing: %d then %d", a.Token(), b.Token())
	}
	if err := a.(*etcdlock.Lease).Put(ctx, "/sysalgo-test/leader", "stale"); !errors.Is(err, fencedlock.ErrStaleToken) {
		t.Fatalf("stale holder wrote: %v", err)
	}
}
