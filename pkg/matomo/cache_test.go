package matomo

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCacheKeySorted(t *testing.T) {
	a := url.Values{"idSite": {"1"}, "date": {"2026-11-01,2026-11-20"}, "period": {"day"}}
	b := url.Values{"period": {"day"}, "idSite": {"1"}, "date": {"2026-11-01,2026-11-20"}}
	if CacheKey("VisitsSummary.get", a) != CacheKey("VisitsSummary.get", b) {
		t.Error("keys differ for the same parameters")
	}
	if CacheKey("VisitsSummary.get", a) == CacheKey("Actions.get", a) {
		t.Error("method not part of the key")
	}
}

func TestCacheTTL(t *testing.T) {
	c := NewCache(0)
	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	calls := 0
	fn := func(context.Context) ([]byte, error) { calls++; return []byte(`{"n":1}`), nil }
	ctx := context.Background()

	if _, hit, _ := c.Do(ctx, "k", time.Minute, fn); hit || calls != 1 {
		t.Fatalf("first call: hit=%v calls=%d", hit, calls)
	}
	if _, hit, _ := c.Do(ctx, "k", time.Minute, fn); !hit || calls != 1 {
		t.Fatalf("second call: hit=%v calls=%d", hit, calls)
	}
	now = now.Add(61 * time.Second)
	if _, hit, _ := c.Do(ctx, "k", time.Minute, fn); hit || calls != 2 {
		t.Fatalf("after expiry: hit=%v calls=%d", hit, calls)
	}
	// ttl 0 bypasses the cache.
	if _, hit, _ := c.Do(ctx, "k", 0, fn); hit || calls != 3 {
		t.Fatalf("ttl 0: hit=%v calls=%d", hit, calls)
	}
}

func TestCacheDoesNotCacheErrors(t *testing.T) {
	c := NewCache(0)
	calls := 0
	boom := errors.New("boom")
	fn := func(context.Context) ([]byte, error) { calls++; return nil, boom }
	for range 2 {
		if _, _, err := c.Do(context.Background(), "k", time.Hour, fn); !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
	}
	if calls != 2 || c.Len() != 0 {
		t.Errorf("calls=%d len=%d", calls, c.Len())
	}
}

func TestCacheMergesConcurrentCalls(t *testing.T) {
	c := NewCache(0)
	var calls atomic.Int32
	release := make(chan struct{})
	fn := func(context.Context) ([]byte, error) {
		calls.Add(1)
		<-release
		return []byte("x"), nil
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if b, _, err := c.Do(context.Background(), "k", 0, fn); err != nil || string(b) != "x" {
				t.Errorf("b=%q err=%v", b, err)
			}
		})
	}
	// Give the goroutines time to join the in-flight call.
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("calls = %d, want 1", n)
	}
}

func TestCacheWaiterHonoursContext(t *testing.T) {
	c := NewCache(0)
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{})
	go func() {
		_, _, _ = c.Do(context.Background(), "k", 0, func(context.Context) ([]byte, error) {
			close(started)
			<-release
			return nil, nil
		})
	}()
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := c.Do(ctx, "k", 0, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestCacheSizeBound(t *testing.T) {
	c := NewCache(400) // entries up to 100 bytes are cached
	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	body := make([]byte, 100)
	ctx := context.Background()
	fn := func(context.Context) ([]byte, error) { return body, nil }
	for i, k := range []string{"a", "b", "c", "d", "e"} {
		_, _, _ = c.Do(ctx, k, time.Duration(i+1)*time.Minute, fn)
	}
	if c.Len() != 4 || c.size != 400 {
		t.Fatalf("len=%d size=%d", c.Len(), c.size)
	}
	if _, ok := c.entries["a"]; ok {
		t.Error("entry closest to expiry should have been evicted")
	}
	// Too large for the cache: returned, not stored.
	big := make([]byte, 101)
	_, _, _ = c.Do(ctx, "big", time.Hour, func(context.Context) ([]byte, error) { return big, nil })
	if _, ok := c.entries["big"]; ok {
		t.Error("oversized body was cached")
	}
}

func TestCacheGetSet(t *testing.T) {
	c := NewCache(1000)
	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	c.Set("a", []byte("x"), time.Minute)
	c.Set("off", []byte("y"), 0)
	c.Set("big", make([]byte, 300), time.Minute) // > maxBytes/4
	if b, ok := c.Get("a"); !ok || string(b) != "x" {
		t.Errorf("Get(a) = %q, %v", b, ok)
	}
	for _, k := range []string{"off", "big", "missing"} {
		if _, ok := c.Get(k); ok {
			t.Errorf("%s must not be cached", k)
		}
	}
	now = now.Add(2 * time.Minute)
	if _, ok := c.Get("a"); ok {
		t.Error("expired entry returned")
	}
	// Do serves entries stored with Set.
	c.Set("b", []byte("z"), time.Minute)
	body, hit, err := c.Do(context.Background(), "b", time.Minute, func(context.Context) ([]byte, error) {
		return nil, errors.New("must not be called")
	})
	if err != nil || !hit || string(body) != "z" {
		t.Errorf("Do = %q, %v, %v", body, hit, err)
	}
}
