package main

import (
	"context"
	"sync/atomic"
	"time"
)

// Clock is the time source shared by the service's components.
type Clock interface{ Now() time.Time }

// errTransient is what the demo directory returns on its injected failures.
const errTransient = Error("directory: transient upstream error")

// memDirectory is a stand-in ProfileSource with latency and injected
// failures, so the cache, singleflight, retry and breaker layers have
// something to do. Replace it with a real client (Graph, LDAP, HR API) at the
// composition root.
type memDirectory struct {
	profiles  map[string]Profile
	latency   time.Duration
	failEvery int64 // every Nth call fails; 0 = never
	down      atomic.Bool
	calls     atomic.Int64
	clock     Clock
}

func newMemDirectory(c Clock, latency time.Duration, failEvery int64) *memDirectory {
	d := &memDirectory{profiles: map[string]Profile{}, latency: latency, failEvery: failEvery, clock: c}
	for _, p := range []Profile{
		{ID: "jdoe", DisplayName: "Jane Doe", Department: "IT Services"},
		{ID: "asmith", DisplayName: "Alex Smith", Department: "Finance"},
		{ID: "lab-001", DisplayName: "Lab Kiosk 001", Department: "Science"},
	} {
		d.profiles[p.ID] = p
	}
	return d
}

func (d *memDirectory) Profile(ctx context.Context, id string) (Profile, error) {
	n := d.calls.Add(1)
	if d.latency > 0 {
		t := time.NewTimer(d.latency)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return Profile{}, ctx.Err()
		}
	}
	if d.down.Load() || (d.failEvery > 0 && n%d.failEvery == 0) {
		return Profile{}, errTransient
	}
	p, ok := d.profiles[id]
	if !ok {
		return Profile{}, ErrNotFound
	}
	p.FetchedAt = d.clock.Now()
	return p, nil
}
