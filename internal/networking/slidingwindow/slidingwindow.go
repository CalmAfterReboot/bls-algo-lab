// Package slidingwindow implements the weighted two-window sliding counter.
//
// A fixed window that resets at :00 lets a client send a full quota at
// 12:00:59 and another at 12:01:01. The sliding counter estimates the rate
// over the trailing window as prev*(1-elapsed/window) + curr, which removes
// that boundary burst in O(1) memory per key (two integers).
//
// For an exact, cross-replica limit see adapters/redislog, which runs an
// atomic Lua sliding *log* in Redis (O(requests) memory per key).
package slidingwindow

import (
	"context"
	"sync"
	"time"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports invalid configuration.
const ErrConfig = Error("slidingwindow: invalid config")

// Clock is the time source.
type Clock interface{ Now() time.Time }

// KeyedLimiter is the port shared by the in-memory Counter and the Redis
// adapter, so a service can switch between them at its composition root.
type KeyedLimiter interface {
	Allow(ctx context.Context, key string) (bool, error)
}

// Config sets the limit per window and the key cap.
type Config struct {
	Limit   int
	Window  time.Duration
	MaxKeys int
}

type state struct {
	start      time.Time
	prev, curr int
}

// Counter is a goroutine-safe in-memory sliding window counter.
type Counter struct {
	mu    sync.Mutex
	cfg   Config
	clock Clock
	keys  map[string]*state
}

// New validates cfg.
func New(cfg Config, c Clock) (*Counter, error) {
	if cfg.Limit < 1 || cfg.Window <= 0 || cfg.MaxKeys < 1 || c == nil {
		return nil, ErrConfig
	}
	return &Counter{cfg: cfg, clock: c, keys: make(map[string]*state)}, nil
}

// Allow reports whether one more request for key fits in the trailing window.
// The context is unused (in-memory) but kept so Counter satisfies KeyedLimiter.
func (c *Counter) Allow(_ context.Context, key string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock.Now()
	start := now.Truncate(c.cfg.Window)
	s, ok := c.keys[key]
	if !ok {
		if len(c.keys) >= c.cfg.MaxKeys {
			c.evictLocked(start)
			if len(c.keys) >= c.cfg.MaxKeys {
				return false, nil // fail closed under key flooding
			}
		}
		s = &state{start: start}
		c.keys[key] = s
	}
	if !s.start.Equal(start) {
		if start.Sub(s.start) == c.cfg.Window {
			s.prev = s.curr
		} else {
			s.prev = 0 // more than one whole window idle
		}
		s.curr, s.start = 0, start
	}
	weight := 1 - float64(now.Sub(start))/float64(c.cfg.Window)
	if float64(s.prev)*weight+float64(s.curr) >= float64(c.cfg.Limit) {
		return false, nil
	}
	s.curr++
	return true, nil
}

func (c *Counter) evictLocked(start time.Time) {
	for k, s := range c.keys {
		if start.Sub(s.start) > c.cfg.Window {
			delete(c.keys, k)
		}
	}
}
