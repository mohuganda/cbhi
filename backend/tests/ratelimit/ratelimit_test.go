package ratelimit_test

import (
	"sync"
	"testing"
	"time"

	"github.com/moh-uganda/cbhi/backend/internal/ratelimit"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newClock() *clock { return &clock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)} }

func TestBurstThenRejectWithRetryAfter(t *testing.T) {
	c := newClock()
	l := ratelimit.New(ratelimit.Rule{Rate: 1, Burst: 3}, ratelimit.WithClock(c.Now))
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("request %d within burst was rejected", i+1)
		}
	}
	ok, wait := l.Allow("a")
	if ok {
		t.Fatal("request beyond burst was allowed")
	}
	if wait <= 0 || wait > time.Second {
		t.Fatalf("retry-after = %v, want (0, 1s]", wait)
	}
}

func TestRefillsAtRateAndCapsAtBurst(t *testing.T) {
	c := newClock()
	l := ratelimit.New(ratelimit.Rule{Rate: 2, Burst: 2}, ratelimit.WithClock(c.Now))
	l.Allow("a")
	l.Allow("a")
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("empty bucket allowed a request")
	}
	c.Advance(500 * time.Millisecond) // 2 tokens/s -> 1 token
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("refilled token was not available")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("only one token should have refilled")
	}
	c.Advance(time.Hour) // refill is capped at burst
	allowed := 0
	for i := 0; i < 5; i++ {
		if ok, _ := l.Allow("a"); ok {
			allowed++
		}
	}
	if allowed != 2 {
		t.Fatalf("allowed %d after long idle, want burst of 2", allowed)
	}
}

func TestKeysAreIndependent(t *testing.T) {
	l := ratelimit.New(ratelimit.Rule{Rate: 1, Burst: 1}, ratelimit.WithClock(newClock().Now))
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("a rejected")
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("b should not share a's bucket")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("a's second request allowed")
	}
}

func TestRefundRestoresTokenUpToBurst(t *testing.T) {
	l := ratelimit.New(ratelimit.Rule{Rate: 0.001, Burst: 1}, ratelimit.WithClock(newClock().Now))
	l.Allow("a")
	l.Refund("a")
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("refunded token was not available")
	}
	l.Refund("a")
	l.Refund("a") // must not exceed burst
	l.Allow("a")
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("refund exceeded burst")
	}
}

func TestDisabledRuleAllowsEverything(t *testing.T) {
	for _, l := range []*ratelimit.Limiter{ratelimit.New(ratelimit.Rule{}), nil} {
		for i := 0; i < 1000; i++ {
			if ok, _ := l.Allow("a"); !ok {
				t.Fatal("disabled limiter rejected a request")
			}
		}
	}
}

func TestFullBucketsAreEvicted(t *testing.T) {
	c := newClock()
	l := ratelimit.New(ratelimit.Rule{Rate: 1, Burst: 2}, ratelimit.WithClock(c.Now))
	l.Allow("idle")
	c.Advance(2 * time.Minute) // "idle" is full again and the sweep interval passed
	l.Allow("active")
	if got := l.Len(); got != 1 {
		t.Fatalf("tracked keys = %d, want 1 after evicting the refilled bucket", got)
	}
}

func TestMaxKeysFailsOpenForNewKeys(t *testing.T) {
	l := ratelimit.New(ratelimit.Rule{Rate: 0.001, Burst: 1}, ratelimit.WithClock(newClock().Now), ratelimit.WithMaxKeys(2))
	l.Allow("a")
	l.Allow("b")
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("c"); !ok {
			t.Fatal("new key rejected while the key table was full")
		}
	}
	if got := l.Len(); got != 2 {
		t.Fatalf("tracked keys = %d, want cap of 2", got)
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("existing keys must still be limited at the cap")
	}
}

func TestConcurrentAllowNeverExceedsBurst(t *testing.T) {
	l := ratelimit.New(ratelimit.Rule{Rate: 0.001, Burst: 50}, ratelimit.WithClock(newClock().Now))
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("shared"); ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 50 {
		t.Fatalf("allowed %d concurrent requests, want exactly 50", allowed)
	}
}
