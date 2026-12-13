// Package lsm is a teaching-sized log-structured merge tree.
//
// Writes go to an in-memory sorted memtable (a skip list). When it reaches
// FlushAt entries it is frozen into an immutable sorted run (an in-memory
// SSTable) with its own Bloom filter, and a new memtable starts. Reads check
// the memtable, then runs newest to oldest; a run's Bloom filter lets a read
// skip it without searching. Deletes write tombstones. Compaction merges all
// runs into one, keeping the newest version of each key and dropping
// tombstones. Sequential writes make LSMs fast to write; the costs are read
// amplification (many runs) and compaction work. When writes outpace
// compaction, real engines throttle writers ("write stalls").
//
// This model has no disk or WAL (see storage/wal). heavy/pebble implements the
// same KV port with github.com/cockroachdb/pebble/v2 for real use.
package lsm

import (
	"context"
	"sort"
	"sync"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/skiplist"
)

// KV is the port services depend on.
type KV interface {
	Put(ctx context.Context, key, value []byte) error
	Get(ctx context.Context, key []byte) ([]byte, bool, error)
	Delete(ctx context.Context, key []byte) error
}

// Rand feeds the memtable's skip list.
type Rand interface{ Uint64() uint64 }

type entry struct {
	val  []byte
	tomb bool
}

type kv struct {
	key string
	entry
}

type run struct {
	items  []kv // sorted by key
	filter *bloom.Filter
}

// Stats counts read-path work, to show what Bloom filters save.
type Stats struct {
	Runs, BloomSkips, RunSearches int
}

// DB is a goroutine-safe in-memory LSM.
type DB struct {
	mu      sync.Mutex
	rnd     Rand
	flushAt int
	mem     *skiplist.List[string, entry]
	runs    []*run // newest first
	stats   Stats
}

// New returns an empty DB that flushes every flushAt entries.
func New(flushAt int, r Rand) *DB {
	if flushAt < 1 {
		flushAt = 1024
	}
	return &DB{rnd: r, flushAt: flushAt, mem: skiplist.New[string, entry](r)}
}

// Put implements KV.
func (d *DB) Put(ctx context.Context, key, value []byte) error {
	return d.write(ctx, string(key), entry{val: append([]byte(nil), value...)})
}

// Delete implements KV by writing a tombstone.
func (d *DB) Delete(ctx context.Context, key []byte) error {
	return d.write(ctx, string(key), entry{tomb: true})
}

func (d *DB) write(ctx context.Context, k string, e entry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mem.Set(k, e)
	if d.mem.Len() >= d.flushAt {
		d.flushLocked()
	}
	return nil
}

func (d *DB) flushLocked() {
	r := &run{}
	d.mem.All(func(k string, e entry) bool { r.items = append(r.items, kv{k, e}); return true })
	r.filter, _ = bloom.NewWithEstimates(uint64(len(r.items)), 0.01)
	for _, it := range r.items {
		r.filter.Add([]byte(it.key))
	}
	d.runs = append([]*run{r}, d.runs...)
	d.mem = skiplist.New[string, entry](d.rnd)
}

// Get implements KV.
func (d *DB) Get(ctx context.Context, key []byte) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	k := string(key)
	if e, ok := d.mem.Get(k); ok {
		return visible(e)
	}
	for _, r := range d.runs {
		if !r.filter.Test(key) {
			d.stats.BloomSkips++
			continue
		}
		d.stats.RunSearches++
		i := sort.Search(len(r.items), func(i int) bool { return r.items[i].key >= k })
		if i < len(r.items) && r.items[i].key == k {
			return visible(r.items[i].entry)
		}
	}
	return nil, false, nil
}

func visible(e entry) ([]byte, bool, error) {
	if e.tomb {
		return nil, false, nil
	}
	return append([]byte(nil), e.val...), true, nil
}

// Compact merges every run into one, newest version wins, tombstones dropped.
func (d *DB) Compact(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.mem.Len() > 0 {
		d.flushLocked()
	}
	newest := map[string]entry{}
	for i := len(d.runs) - 1; i >= 0; i-- { // oldest first; newer overwrite
		for _, it := range d.runs[i].items {
			newest[it.key] = it.entry
		}
	}
	merged := &run{}
	for k, e := range newest {
		if !e.tomb {
			merged.items = append(merged.items, kv{k, e})
		}
	}
	sort.Slice(merged.items, func(i, j int) bool { return merged.items[i].key < merged.items[j].key })
	merged.filter, _ = bloom.NewWithEstimates(uint64(max(1, len(merged.items))), 0.01)
	for _, it := range merged.items {
		merged.filter.Add([]byte(it.key))
	}
	d.runs = []*run{merged}
	return nil
}

// Stats reports run count and read-path counters.
func (d *DB) Stats() Stats {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.stats
	s.Runs = len(d.runs)
	return s
}
