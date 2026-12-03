// Package ratelimit implements an in-memory, keyed token bucket limiter.
//
// Each key (a client IP, user ID, account name, ...) owns a bucket that holds
// at most Burst tokens and refills continuously at Rate tokens per second.
// A request spends one token; when the bucket is empty it is rejected until
// enough time has passed to refill a token. Buckets are refilled lazily on
// access, so idle keys cost nothing but memory, and buckets that have refilled
// completely are evicted because a full bucket behaves exactly like a new one.
//
// State is per process: separate API replicas each enforce their own limits.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

// Rule configures one limiter: a sustained Rate (tokens per second) and the
// Burst, the bucket capacity, which is the number of requests allowed at once.
type Rule struct {
	Rate  float64
	Burst int
}

// Enabled reports whether the rule limits anything.
func (r Rule) Enabled() bool { return r.Rate > 0 && r.Burst > 0 }

// DefaultMaxKeys bounds memory use when many distinct keys are active at once.
const DefaultMaxKeys = 100_000

const sweepInterval = time.Minute

type bucket struct {
	tokens float64
	last   time.Time
}

// Limiter is safe for concurrent use.
type Limiter struct {
	rule      Rule
	maxKeys   int
	now       func() time.Time
	mu        sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
}

// Option customises a Limiter.
type Option func(*Limiter)

// WithClock replaces time.Now, for tests.
func WithClock(now func() time.Time) Option { return func(l *Limiter) { l.now = now } }

// WithMaxKeys overrides DefaultMaxKeys.
func WithMaxKeys(n int) Option { return func(l *Limiter) { l.maxKeys = n } }

// New returns a limiter for rule. A disabled rule yields a limiter that
// allows every request.
func New(rule Rule, options ...Option) *Limiter {
	l := &Limiter{rule: rule, maxKeys: DefaultMaxKeys, now: time.Now, buckets: make(map[string]*bucket)}
	for _, option := range options {
		option(l)
	}
	l.lastSweep = l.now()
	return l
}

// Allow spends one token from key's bucket. When the bucket is empty it
// returns false and how long the caller should wait before retrying.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	if l == nil || !l.rule.Enabled() {
		return true, 0
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= sweepInterval || len(l.buckets) >= l.maxKeys {
		l.sweep(now)
	}
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= l.maxKeys {
			// Fail open rather than reject unrelated clients when the key
			// table is saturated; the cap exists to bound memory.
			return true, 0
		}
		b = &bucket{tokens: float64(l.rule.Burst), last: now}
		l.buckets[key] = b
	}
	l.refill(b, now)
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.rule.Rate * float64(time.Second))
	return false, wait
}

// Refund returns one token to key's bucket, never exceeding Burst. It lets a
// caller charge only for some outcomes, such as failed login attempts.
func (l *Limiter) Refund(key string) {
	if l == nil || !l.rule.Enabled() {
		return
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		return
	}
	l.refill(b, now)
	b.tokens = math.Min(float64(l.rule.Burst), b.tokens+1)
}

// Len reports how many keys are tracked.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

func (l *Limiter) refill(b *bucket, now time.Time) {
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(float64(l.rule.Burst), b.tokens+elapsed*l.rule.Rate)
	}
	b.last = now
}

// sweep drops buckets that would be full by now; they are indistinguishable
// from absent ones, so eviction never grants or removes allowance.
func (l *Limiter) sweep(now time.Time) {
	full := float64(l.rule.Burst)
	for key, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rule.Rate >= full {
			delete(l.buckets, key)
		}
	}
	l.lastSweep = now
}
