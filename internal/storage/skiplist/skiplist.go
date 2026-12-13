// Package skiplist implements an ordered map as a skip list (Pugh, 1990).
//
// Each node is promoted to the next level with probability 1/4, giving
// "express lanes": a search drops down a level whenever the next key would
// overshoot, for O(log n) expected search, insert, delete and ordered range
// scans. Skip lists are the classic LSM memtable (LevelDB, RocksDB, Badger)
// because they are simple and iterate in order. Randomness is injected so
// tests are reproducible. adapters/skipmapx wraps
// github.com/zhangyunhao116/skipmap (lock-free; last release v0.10.1, 2022).
package skiplist

import (
	"cmp"
	"sync"
)

const maxLevel = 24

// Rand supplies random bits for level selection.
type Rand interface{ Uint64() uint64 }

type node[K cmp.Ordered, V any] struct {
	key  K
	val  V
	next []*node[K, V]
}

// List is a goroutine-safe ordered map.
type List[K cmp.Ordered, V any] struct {
	mu    sync.RWMutex
	head  *node[K, V]
	level int
	n     int
	rnd   Rand
}

// New returns an empty list.
func New[K cmp.Ordered, V any](r Rand) *List[K, V] {
	return &List[K, V]{head: &node[K, V]{next: make([]*node[K, V], maxLevel)}, level: 1, rnd: r}
}

func (l *List[K, V]) randomLevel() int {
	lvl, r := 1, l.rnd.Uint64()
	for lvl < maxLevel && r&3 == 0 {
		lvl++
		r >>= 2
	}
	return lvl
}

// Set inserts or replaces key.
func (l *List[K, V]) Set(key K, val V) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var update [maxLevel]*node[K, V]
	x := l.head
	for i := l.level - 1; i >= 0; i-- {
		for x.next[i] != nil && x.next[i].key < key {
			x = x.next[i]
		}
		update[i] = x
	}
	if nx := x.next[0]; nx != nil && nx.key == key {
		nx.val = val
		return
	}
	lvl := l.randomLevel()
	if lvl > l.level {
		for i := l.level; i < lvl; i++ {
			update[i] = l.head
		}
		l.level = lvl
	}
	nd := &node[K, V]{key: key, val: val, next: make([]*node[K, V], lvl)}
	for i := range lvl {
		nd.next[i] = update[i].next[i]
		update[i].next[i] = nd
	}
	l.n++
}

// Get returns the value for key.
func (l *List[K, V]) Get(key K) (V, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	x := l.head
	for i := l.level - 1; i >= 0; i-- {
		for x.next[i] != nil && x.next[i].key < key {
			x = x.next[i]
		}
	}
	if nx := x.next[0]; nx != nil && nx.key == key {
		return nx.val, true
	}
	var zero V
	return zero, false
}

// Delete removes key and reports whether it existed.
func (l *List[K, V]) Delete(key K) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	var update [maxLevel]*node[K, V]
	x := l.head
	for i := l.level - 1; i >= 0; i-- {
		for x.next[i] != nil && x.next[i].key < key {
			x = x.next[i]
		}
		update[i] = x
	}
	target := x.next[0]
	if target == nil || target.key != key {
		return false
	}
	for i := range target.next {
		update[i].next[i] = target.next[i]
	}
	for l.level > 1 && l.head.next[l.level-1] == nil {
		l.level--
	}
	l.n--
	return true
}

// Ascend visits keys in [from, to) in order until fn returns false.
func (l *List[K, V]) Ascend(from, to K, fn func(K, V) bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	x := l.head
	for i := l.level - 1; i >= 0; i-- {
		for x.next[i] != nil && x.next[i].key < from {
			x = x.next[i]
		}
	}
	for x = x.next[0]; x != nil && x.key < to; x = x.next[0] {
		if !fn(x.key, x.val) {
			return
		}
	}
}

// All visits every key in order until fn returns false.
func (l *List[K, V]) All(fn func(K, V) bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for x := l.head.next[0]; x != nil; x = x.next[0] {
		if !fn(x.key, x.val) {
			return
		}
	}
}

// Len reports the number of keys.
func (l *List[K, V]) Len() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.n
}
