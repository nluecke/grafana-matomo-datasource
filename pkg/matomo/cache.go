package matomo

import (
	"context"
	"net/url"
	"sync"
	"time"
)

// Cache keeps raw API responses in memory with a TTL per entry and a size bound, and
// merges concurrent identical requests (several panels of one dashboard asking for the
// same report) into one call to Matomo. Errors are never cached.
type Cache struct {
	mu       sync.Mutex
	entries  map[string]cacheEntry
	inflight map[string]*call
	size     int
	maxBytes int
	now      func() time.Time
}

type cacheEntry struct {
	body    []byte
	expires time.Time
}

type call struct {
	done chan struct{}
	body []byte
	err  error
}

// DefaultCacheBytes bounds the cached response bytes per data source instance.
const DefaultCacheBytes = 128 << 20

// NewCache creates a cache holding at most maxBytes of response bodies.
func NewCache(maxBytes int) *Cache {
	if maxBytes <= 0 {
		maxBytes = DefaultCacheBytes
	}
	return &Cache{
		entries:  map[string]cacheEntry{},
		inflight: map[string]*call{},
		maxBytes: maxBytes,
		now:      time.Now,
	}
}

// CacheKey builds a key from the method and the (sorted) parameters. The token is not
// part of the parameters; a cache belongs to one data source instance, whose token is
// fixed (settings changes create a new instance).
func CacheKey(method string, params url.Values) string {
	return method + "?" + params.Encode()
}

// Do returns the cached body for key or calls fn. ttl <= 0 bypasses the cache, but still
// merges concurrent identical calls. hit reports whether the body came from the cache.
func (c *Cache) Do(ctx context.Context, key string, ttl time.Duration, fn func(context.Context) ([]byte, error)) (body []byte, hit bool, err error) {
	c.mu.Lock()
	if ttl > 0 {
		if e, ok := c.entries[key]; ok {
			if c.now().Before(e.expires) {
				c.mu.Unlock()
				return e.body, true, nil
			}
			c.removeLocked(key)
		}
	}
	if cl, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-cl.done:
			return cl.body, false, cl.err
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	cl := &call{done: make(chan struct{})}
	c.inflight[key] = cl
	c.mu.Unlock()

	// The shared call must not be cancelled by the first caller's context alone; it is
	// bounded by the HTTP client timeout instead.
	cl.body, cl.err = fn(context.WithoutCancel(ctx))

	c.mu.Lock()
	delete(c.inflight, key)
	if cl.err == nil {
		c.setLocked(key, cl.body, ttl)
	}
	c.mu.Unlock()
	close(cl.done)
	return cl.body, false, cl.err
}

// Get returns a cached, unexpired body.
func (c *Cache) Get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || !c.now().Before(e.expires) {
		return nil, false
	}
	return e.body, true
}

// Set stores a body fetched outside of Do (e.g. as part of a bulk request).
func (c *Cache) Set(key string, body []byte, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setLocked(key, body, ttl)
}

func (c *Cache) setLocked(key string, body []byte, ttl time.Duration) {
	if ttl <= 0 || len(body) > c.maxBytes/4 {
		return
	}
	c.removeLocked(key)
	c.entries[key] = cacheEntry{body: body, expires: c.now().Add(ttl)}
	c.size += len(body)
	c.evictLocked()
}

func (c *Cache) removeLocked(key string) {
	if e, ok := c.entries[key]; ok {
		c.size -= len(e.body)
		delete(c.entries, key)
	}
}

// evictLocked drops expired entries, then the entries closest to expiry, until the size
// bound holds.
func (c *Cache) evictLocked() {
	if c.size <= c.maxBytes {
		return
	}
	now := c.now()
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			c.removeLocked(k)
		}
	}
	for c.size > c.maxBytes {
		var victim string
		var first time.Time
		for k, e := range c.entries {
			if victim == "" || e.expires.Before(first) {
				victim, first = k, e.expires
			}
		}
		c.removeLocked(victim)
	}
}

// Len returns the number of cached entries.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
