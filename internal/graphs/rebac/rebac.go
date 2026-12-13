// Package rebac implements Zanzibar-style relationship-based access control.
//
// Authorisation data is a set of tuples "object#relation@subject", where the
// subject is a user ("user:alice") or a userset ("group:eng#member"). A schema
// rewrites relations: a relation can include other relations on the same
// object ("viewer includes editor") and inherit through another object
// ("doc viewer includes the viewers of its parent folder"). Check walks this
// graph depth-first with a depth limit and a visited set.
//
// Consistency: Zanzibar's "new enemy" problem is a check answered from state
// older than a revocation. Every write returns a Revision; callers pass it to
// CheckAt, which refuses to answer from an older store (ErrStale) instead of
// silently using stale data. heavy/openfga implements the same Authorizer port
// with OpenFGA's Check API.
package rebac

import (
	"context"
	"strings"
	"sync"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrStale means the store is older than the caller's revision token.
	ErrStale = Error("rebac: store older than requested revision")
	// ErrDepth means the rewrite graph is deeper than MaxDepth.
	ErrDepth = Error("rebac: max check depth exceeded")
	// ErrTuple reports a malformed tuple.
	ErrTuple = Error("rebac: malformed tuple")
)

// Revision is a monotonically increasing store version (a "zookie").
type Revision uint64

// Tuple is object#relation@subject; objects are "type:id".
type Tuple struct{ Object, Relation, Subject string }

// Inherit pulls Relation from objects linked through Via
// (doc#parent@folder:x plus folder viewer => doc viewer).
type Inherit struct{ Via, Relation string }

// Rule is the rewrite for one relation.
type Rule struct {
	Includes []string  // relations on the same object
	Inherits []Inherit // tuple-to-userset
}

// Schema maps object type -> relation -> rule.
type Schema map[string]map[string]Rule

// Authorizer is the port application code depends on.
type Authorizer interface {
	Check(ctx context.Context, user, relation, object string) (bool, error)
}

// Store holds tuples in memory. Safe for concurrent use.
type Store struct {
	mu   sync.RWMutex
	rev  Revision
	subj map[[2]string]map[string]bool // (object, relation) -> subjects
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{subj: map[[2]string]map[string]bool{}} }

// Write adds tuples and returns the new revision.
func (s *Store) Write(ts ...Tuple) (Revision, error) { return s.apply(true, ts) }

// Delete removes tuples and returns the new revision.
func (s *Store) Delete(ts ...Tuple) (Revision, error) { return s.apply(false, ts) }

func (s *Store) apply(add bool, ts []Tuple) (Revision, error) {
	for _, t := range ts {
		if !strings.Contains(t.Object, ":") || t.Relation == "" || !strings.Contains(t.Subject, ":") {
			return 0, ErrTuple
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range ts {
		k := [2]string{t.Object, t.Relation}
		if add {
			if s.subj[k] == nil {
				s.subj[k] = map[string]bool{}
			}
			s.subj[k][t.Subject] = true
		} else {
			delete(s.subj[k], t.Subject)
		}
	}
	s.rev++
	return s.rev, nil
}

// Checker evaluates checks against a Store and Schema.
type Checker struct {
	schema   Schema
	store    *Store
	maxDepth int
}

// NewChecker wires the schema and store.
func NewChecker(schema Schema, store *Store, maxDepth int) *Checker {
	if maxDepth < 1 {
		maxDepth = 25
	}
	return &Checker{schema: schema, store: store, maxDepth: maxDepth}
}

// Check implements Authorizer at the latest revision.
func (c *Checker) Check(ctx context.Context, user, relation, object string) (bool, error) {
	return c.CheckAt(ctx, user, relation, object, 0)
}

// CheckAt answers only if the store is at least atLeast.
func (c *Checker) CheckAt(ctx context.Context, user, relation, object string, atLeast Revision) (bool, error) {
	c.store.mu.RLock()
	defer c.store.mu.RUnlock()
	if c.store.rev < atLeast {
		return false, ErrStale
	}
	return c.check(ctx, user, relation, object, 0, map[[2]string]bool{})
}

func (c *Checker) check(ctx context.Context, user, rel, obj string, depth int, seen map[[2]string]bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if depth > c.maxDepth {
		return false, ErrDepth
	}
	k := [2]string{obj, rel}
	if seen[k] {
		return false, nil
	}
	seen[k] = true
	for s := range c.store.subj[k] { // direct tuples
		if s == user {
			return true, nil
		}
		if o, r, ok := strings.Cut(s, "#"); ok { // userset: group:eng#member
			if found, err := c.check(ctx, user, r, o, depth+1, seen); found || err != nil {
				return found, err
			}
		}
	}
	typ, _, _ := strings.Cut(obj, ":")
	rule := c.schema[typ][rel]
	for _, inc := range rule.Includes {
		if found, err := c.check(ctx, user, inc, obj, depth+1, seen); found || err != nil {
			return found, err
		}
	}
	for _, in := range rule.Inherits {
		for parent := range c.store.subj[[2]string{obj, in.Via}] {
			if found, err := c.check(ctx, user, in.Relation, parent, depth+1, seen); found || err != nil {
				return found, err
			}
		}
	}
	return false, nil
}
