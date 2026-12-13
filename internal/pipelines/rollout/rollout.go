// Package rollout assigns users, devices or sites to progressive-delivery
// rings with deterministic hashing.
//
// bucket = FNV-1a(salt | feature | id) mod 10,000 gives every entity a stable
// position in [0, 10000) for each feature. An entity is enabled when its
// bucket is below the rollout percentage (in basis points), so raising
// 1% -> 10% -> 50% only ever adds entities: nobody flaps between versions.
// rand() < pct would re-roll on every request and bounce the same user
// between v1 and v2. The salt (for example the experiment ID) stops the same
// users from always landing in the first ring of every feature.
package rollout

import (
	"hash/fnv"
	"sort"
)

// Bucket returns a stable bucket in [0, 10000).
func Bucket(salt, feature, id string) uint32 {
	h := fnv.New64a()
	for _, s := range []string{salt, feature, id} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	x := h.Sum64()
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	return uint32(x % 10_000)
}

// Enabled reports whether id is inside a rollout of basisPoints/10,000.
func Enabled(salt, feature, id string, basisPoints uint32) bool {
	return Bucket(salt, feature, id) < basisPoints
}

// Ring is one stage of a rollout plan.
type Ring struct {
	Name        string
	BasisPoints uint32 // cumulative coverage
}

// Plan is an ordered list of rings (for example canary 1%, early 10%, broad 50%, all 100%).
type Plan struct {
	Salt, Feature string
	Rings         []Ring
}

// RingOf returns the first ring that includes id, or "" if none yet.
func (p Plan) RingOf(id string) string {
	rings := append([]Ring(nil), p.Rings...)
	sort.Slice(rings, func(i, j int) bool { return rings[i].BasisPoints < rings[j].BasisPoints })
	b := Bucket(p.Salt, p.Feature, id)
	for _, r := range rings {
		if b < r.BasisPoints {
			return r.Name
		}
	}
	return ""
}
