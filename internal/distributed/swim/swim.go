// Package swim implements the membership state machine at the heart of SWIM
// gossip (Das, Gupta & Motivala, 2002), as used by HashiCorp memberlist,
// Serf, Consul and Nomad.
//
// Each round a node pings one random peer; if it gets no ack (even through
// k indirect pings) it gossips "suspect". Suspicion becomes "dead" after a
// timeout unless the suspect refutes it. Updates carry an incarnation number
// that only the member itself increments, and precedence rules make every
// node converge on the same view: alive{i} beats suspect{j} when i > j,
// suspect{i} beats alive{j} when i >= j, and dead{i} beats both when
// i >= j. A node told it is suspect refutes by bumping its incarnation, and a
// dead node rejoins with a newer one (memberlist state.go:1073 accepts an
// alive message only when its incarnation is newer). Networking and encryption
// live in heavy/hashicorp (memberlist); always set its SecretKey, or any host
// on the network can join and poison the membership view.
package swim

import (
	"sort"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrKeyLength rejects gossip keys that are not AES-128/192/256 sized.
const ErrKeyLength = Error("swim: gossip key must be 16, 24 or 32 bytes")

// ValidateKey checks a memberlist SecretKey length (memberlist config.go:188-190).
func ValidateKey(k []byte) error {
	switch len(k) {
	case 16, 24, 32:
		return nil
	}
	return ErrKeyLength
}

// Status of a member.
type Status int

// Statuses.
const (
	Alive Status = iota
	Suspect
	Dead
)

func (s Status) String() string { return [...]string{"alive", "suspect", "dead"}[s] }

// Update is one gossiped fact.
type Update struct {
	Name        string
	Incarnation uint64
	Status      Status
}

// Clock is the time source.
type Clock interface{ Now() time.Time }

type member struct {
	Update
	since time.Time
}

// Table is one node's membership view. Safe for concurrent use.
type Table struct {
	mu      sync.Mutex
	self    string
	clock   Clock
	timeout time.Duration
	m       map[string]*member
}

// New creates a view containing self as alive.
func New(self string, c Clock, suspicionTimeout time.Duration) *Table {
	t := &Table{self: self, clock: c, timeout: suspicionTimeout, m: map[string]*member{}}
	t.m[self] = &member{Update: Update{Name: self, Status: Alive}, since: c.Now()}
	return t
}

func overrides(n, cur Update) bool {
	switch n.Status {
	case Alive: // also how a dead member rejoins: with a newer incarnation
		return n.Incarnation > cur.Incarnation
	case Suspect:
		switch cur.Status {
		case Alive:
			return n.Incarnation >= cur.Incarnation
		case Suspect:
			return n.Incarnation > cur.Incarnation
		}
		return false
	default: // Dead
		return cur.Status != Dead && n.Incarnation >= cur.Incarnation
	}
}

// Apply merges a gossiped update. It returns the update to re-gossip, if any
// (for a refutation that is a fresh Alive for self).
func (t *Table) Apply(u Update) (Update, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.Now()
	if u.Name == t.self {
		me := t.m[t.self]
		if u.Status != Alive && u.Incarnation >= me.Incarnation {
			me.Incarnation = u.Incarnation + 1 // refute
			me.since = now
			return me.Update, true
		}
		return Update{}, false
	}
	cur, ok := t.m[u.Name]
	if !ok {
		t.m[u.Name] = &member{Update: u, since: now}
		return u, true
	}
	if !overrides(u, cur.Update) {
		return Update{}, false
	}
	cur.Update, cur.since = u, now
	return u, true
}

// Tick promotes expired suspicions to dead and returns the new facts.
func (t *Table) Tick() []Update {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.Now()
	var out []Update
	for _, m := range t.m {
		if m.Status == Suspect && now.Sub(m.since) >= t.timeout {
			m.Status, m.since = Dead, now
			out = append(out, m.Update)
		}
	}
	return out
}

// Members returns a sorted snapshot.
func (t *Table) Members() []Update {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Update, 0, len(t.m))
	for _, m := range t.m {
		out = append(out, m.Update)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
