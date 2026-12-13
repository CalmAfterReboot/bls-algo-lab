// Package otterv2 provides github.com/maypok86/otter/v2 as a tinylfu.Cache.
//
// Verified against otter v2.4.0 source: cache.go:66
// Must[K comparable, V any](o *Options[K, V]) *Cache[K, V], :96
// GetIfPresent(key K) (V, bool), :119 Set(key K, value V) (V, bool);
// options.go Options fields include MaximumSize, ExpiryCalculator and Clock;
// expiry_calculator.go:103 ExpiryWriting[K, V](duration time.Duration).
// The v1 MustBuilder/WithTTL/Build API from the draft does not exist in v2.
package otterv2

import (
	"time"

	"github.com/maypok86/otter/v2"
)

// Cache wraps an otter cache.
type Cache[K comparable, V any] struct{ c *otter.Cache[K, V] }

// New returns a cache bounded to size entries, expiring ttl after write.
func New[K comparable, V any](size int, ttl time.Duration) *Cache[K, V] {
	return &Cache[K, V]{c: otter.Must(&otter.Options[K, V]{
		MaximumSize:      size,
		ExpiryCalculator: otter.ExpiryWriting[K, V](ttl),
	})}
}

// Get implements tinylfu.Cache.
func (c *Cache[K, V]) Get(k K) (V, bool) { return c.c.GetIfPresent(k) }

// Set implements tinylfu.Cache.
func (c *Cache[K, V]) Set(k K, v V) { c.c.Set(k, v) }
