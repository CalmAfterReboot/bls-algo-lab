// Package bplustree is an in-memory B+ tree: high fan-out internal nodes hold
// only separator keys, and all values live in leaves linked left to right.
//
// A lookup descends one node per level, so with fan-out B a tree of N keys is
// about log_B(N) levels deep (three or four page reads for billions of rows
// on disk). Range scans find the first leaf, then follow next pointers.
// Inserts split a full node in two and push a separator up; the root splits
// last, so the tree stays balanced. Random keys (UUIDv4) split pages all over
// the tree; time-ordered keys (UUIDv7, ULID) append to the rightmost leaf.
//
// This is a reference implementation (insert, get, range; delete is lazy and
// does not merge underfull nodes). adapters/bboltkv implements the KV port
// with go.etcd.io/bbolt, an on-disk B+ tree used by etcd.
package bplustree

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"sync"
)

// KV is the byte-oriented port that bboltkv and MemKV implement.
type KV interface {
	Put(ctx context.Context, key, value []byte) error
	Get(ctx context.Context, key []byte) ([]byte, bool, error)
}

type bnode[K cmp.Ordered, V any] struct {
	leaf     bool
	keys     []K
	vals     []V
	children []*bnode[K, V]
	next     *bnode[K, V]
}

// Tree is a goroutine-safe B+ tree with at most Order keys per node.
type Tree[K cmp.Ordered, V any] struct {
	mu    sync.RWMutex
	root  *bnode[K, V]
	order int
	size  int
}

// New returns an empty tree (order >= 3; 64 is a sensible in-memory default).
func New[K cmp.Ordered, V any](order int) *Tree[K, V] {
	order = max(order, 3)
	return &Tree[K, V]{root: &bnode[K, V]{leaf: true}, order: order}
}

// Put inserts or replaces key.
func (t *Tree[K, V]) Put(key K, val V) {
	t.mu.Lock()
	defer t.mu.Unlock()
	sep, right, added := t.insert(t.root, key, val)
	if added {
		t.size++
	}
	if right != nil { // root split: tree grows one level
		t.root = &bnode[K, V]{keys: []K{sep}, children: []*bnode[K, V]{t.root, right}}
	}
}

func (t *Tree[K, V]) insert(n *bnode[K, V], key K, val V) (K, *bnode[K, V], bool) {
	var zero K
	if n.leaf {
		i, found := slices.BinarySearch(n.keys, key)
		if found {
			n.vals[i] = val
			return zero, nil, false
		}
		n.keys = slices.Insert(n.keys, i, key)
		n.vals = slices.Insert(n.vals, i, val)
		if len(n.keys) <= t.order {
			return zero, nil, true
		}
		mid := len(n.keys) / 2
		right := &bnode[K, V]{leaf: true, keys: slices.Clone(n.keys[mid:]), vals: slices.Clone(n.vals[mid:]), next: n.next}
		n.keys, n.vals, n.next = n.keys[:mid:mid], n.vals[:mid:mid], right
		return right.keys[0], right, true
	}
	i := sort.Search(len(n.keys), func(i int) bool { return n.keys[i] > key })
	sep, right, added := t.insert(n.children[i], key, val)
	if right == nil {
		return zero, nil, added
	}
	n.keys = slices.Insert(n.keys, i, sep)
	n.children = slices.Insert(n.children, i+1, right)
	if len(n.keys) <= t.order {
		return zero, nil, added
	}
	mid := len(n.keys) / 2
	up := n.keys[mid]
	r := &bnode[K, V]{keys: slices.Clone(n.keys[mid+1:]), children: slices.Clone(n.children[mid+1:])}
	n.keys, n.children = n.keys[:mid:mid], n.children[:mid+1:mid+1]
	return up, r, added
}

func (t *Tree[K, V]) leafFor(key K) *bnode[K, V] {
	n := t.root
	for !n.leaf {
		n = n.children[sort.Search(len(n.keys), func(i int) bool { return n.keys[i] > key })]
	}
	return n
}

// Get returns the value for key.
func (t *Tree[K, V]) Get(key K) (V, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	n := t.leafFor(key)
	if i, ok := slices.BinarySearch(n.keys, key); ok {
		return n.vals[i], true
	}
	var zero V
	return zero, false
}

// Range visits keys in [from, to) in order until fn returns false.
func (t *Tree[K, V]) Range(from, to K, fn func(K, V) bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	n := t.leafFor(from)
	i, _ := slices.BinarySearch(n.keys, from)
	for ; n != nil; n, i = n.next, 0 {
		for ; i < len(n.keys); i++ {
			if n.keys[i] >= to || !fn(n.keys[i], n.vals[i]) {
				return
			}
		}
	}
}

// Height is the number of levels (1 for a single leaf).
func (t *Tree[K, V]) Height() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	h := 1
	for n := t.root; !n.leaf; n = n.children[0] {
		h++
	}
	return h
}

// Len reports the number of keys.
func (t *Tree[K, V]) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.size
}

// MemKV adapts Tree[string, []byte] to KV.
type MemKV struct{ t *Tree[string, []byte] }

// NewMemKV returns an in-memory KV.
func NewMemKV(order int) *MemKV { return &MemKV{t: New[string, []byte](order)} }

// Put implements KV.
func (m *MemKV) Put(ctx context.Context, k, v []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.t.Put(string(k), slices.Clone(v))
	return nil
}

// Get implements KV.
func (m *MemKV) Get(ctx context.Context, k []byte) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	v, ok := m.t.Get(string(k))
	return slices.Clone(v), ok, nil
}
