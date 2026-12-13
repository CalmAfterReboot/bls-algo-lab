// Package buraksezer wraps github.com/buraksezer/consistent: partitioned
// consistent hashing with bounded loads (no member gets more than Load times
// the average partition count).
//
// Verified against buraksezer/consistent v1.1.0 source: consistent.go:129
// New(members []Member, config Config) *Consistent; Config{Hasher Hasher;
// PartitionCount int; ReplicationFactor int; Load float64}; Hasher is
// Sum64([]byte) uint64 and Member is String() string; :346
// LocateKey(key []byte) Member; :262 Add, :284 Remove(name string).
package buraksezer

import (
	"github.com/buraksezer/consistent"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/hashring"
)

type member string

func (m member) String() string { return string(m) }

// Ring wraps a consistent.Consistent.
type Ring struct{ c *consistent.Consistent }

// New builds a ring. 271 partitions, replication 20 and load 1.25 are the
// values from the library's README example; tune them for your fleet.
func New(members []string, h hashring.Hasher) *Ring {
	ms := make([]consistent.Member, len(members))
	for i, m := range members {
		ms[i] = member(m)
	}
	return &Ring{c: consistent.New(ms, consistent.Config{PartitionCount: 271, ReplicationFactor: 20, Load: 1.25, Hasher: h})}
}

// Locate returns the owner of key.
func (r *Ring) Locate(key string) string { return r.c.LocateKey([]byte(key)).String() }

// Add joins a member.
func (r *Ring) Add(m string) { r.c.Add(member(m)) }

// Remove drops a member.
func (r *Ring) Remove(m string) { r.c.Remove(m) }
