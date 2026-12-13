// Package redislog is an exact sliding-log limiter in Redis, shared by every
// replica, implementing slidingwindow.KeyedLimiter.
//
// Fixes in the draft: the score bound is built with strconv (not
// string(rune(int64)), which yields a UTF-8 code point), the trim/count/add
// runs as ONE atomic Lua script instead of a racy pipeline, and rejected
// requests are not added, so an attacker cannot extend their own lockout.
//
// Verified against github.com/redis/go-redis/v9 v9.24.0 source:
// script.go NewScript(src string) *Script and
// (*Script).Run(ctx, c Scripter, keys []string, args ...interface{}) *Cmd
// (Run tries EVALSHA first and falls back to EVAL); command.go:888
// (*Cmd).Int() (int, error).
package redislog

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Clock is the time source.
type Clock interface{ Now() time.Time }

// IDs returns a unique member per request (for example a ULID); duplicate
// members would collapse inside the sorted set and undercount.
type IDs func() string

const script = `
local key, now, window, limit, member = KEYS[1], tonumber(ARGV[1]), tonumber(ARGV[2]), tonumber(ARGV[3]), ARGV[4]
redis.call('ZREMRANGEBYSCORE', key, '-inf', now - window)
if redis.call('ZCARD', key) >= limit then return 0 end
redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window)
return 1`

// Limiter is an atomic Redis sliding-log limiter.
type Limiter struct {
	rdb    redis.Scripter
	script *redis.Script
	limit  int
	window time.Duration
	clock  Clock
	ids    IDs
}

// New wires a Redis client (any redis.Scripter: Client, ClusterClient, Ring).
func New(rdb redis.Scripter, limit int, window time.Duration, c Clock, ids IDs) (*Limiter, error) {
	if rdb == nil || limit < 1 || window <= 0 || c == nil || ids == nil {
		return nil, fmt.Errorf("redislog: invalid config")
	}
	return &Limiter{rdb: rdb, script: redis.NewScript(script), limit: limit, window: window, clock: c, ids: ids}, nil
}

// Allow implements slidingwindow.KeyedLimiter. On Redis errors it returns the
// error; the caller chooses fail-open or fail-closed explicitly.
func (l *Limiter) Allow(ctx context.Context, key string) (bool, error) {
	now := strconv.FormatInt(l.clock.Now().UnixMilli(), 10)
	win := strconv.FormatInt(l.window.Milliseconds(), 10)
	n, err := l.script.Run(ctx, l.rdb, []string{key}, now, win, strconv.Itoa(l.limit), l.ids()).Int()
	if err != nil {
		return false, fmt.Errorf("redislog: %w", err)
	}
	return n == 1, nil
}
