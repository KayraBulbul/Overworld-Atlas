package minecraft

import (
	"context"
	"sync"
	"time"
)

const defaultMaxStaleAge = 90 * time.Second

type Cache struct {
	status      Status
	fetchedAt   time.Time
	expiresAt   time.Time
	hasValue    bool
	refreshing  bool
	ttl         time.Duration
	maxStaleAge time.Duration
	mu          sync.Mutex
	wg          sync.WaitGroup
	query       func(context.Context, string) Status
	now         func() time.Time
}

func NewCache(ttl time.Duration, query func(context.Context, string) Status) *Cache {
	maxStale := defaultMaxStaleAge
	if ttl > maxStale {
		maxStale = ttl
	}
	return &Cache{
		ttl:         ttl,
		maxStaleAge: maxStale,
		query:       query,
		now:         time.Now,
	}
}

func isUsableStatus(status Status) bool {
	return status.State == StateOnline || status.State == StateOffline
}

func (c *Cache) currentTime() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// Get returns the cached status when fresh, triggers a single non-blocking
// refresh during the bounded stale-while-revalidate window (up to maxStaleAge),
// and otherwise performs a blocking singleflight probe detached from caller cancellation.
func (c *Cache) Get(ctx context.Context, address string) Status {
	c.mu.Lock()

	now := c.currentTime()

	if c.hasValue && now.Before(c.expiresAt) {
		cached := c.status
		cached.Cached = true
		c.mu.Unlock()
		return cached
	}

	if c.hasValue && now.Sub(c.fetchedAt) < c.maxStaleAge {
		cached := c.status
		cached.Cached = true
		if !c.refreshing {
			c.refreshing = true
			c.wg.Add(1)
			go c.refreshAsync(context.WithoutCancel(ctx), address)
		}
		c.mu.Unlock()
		return cached
	}

	defer c.mu.Unlock()

	status := c.query(context.WithoutCancel(ctx), address)
	return c.applyRefreshLocked(status, c.currentTime())
}

func (c *Cache) refreshAsync(ctx context.Context, address string) {
	defer c.wg.Done()

	status := c.query(ctx, address)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.refreshing = false
	c.applyRefreshLocked(status, c.currentTime())
}

func (c *Cache) applyRefreshLocked(fresh Status, now time.Time) Status {
	// Keep a previously usable status while within the staleness ceiling so a
	// transient probe failure does not flicker to unavailable, without letting
	// stale data live forever.
	if fresh.State == StateUnavailable && c.hasValue && isUsableStatus(c.status) && now.Sub(c.fetchedAt) < c.maxStaleAge {
		stale := c.status
		stale.Cached = true
		stale.Stale = true
		c.status = stale
		c.expiresAt = now.Add(c.ttl)
		return stale
	}

	fresh.Stale = false
	fresh.Cached = false
	c.status = fresh
	c.hasValue = true
	c.fetchedAt = now
	c.expiresAt = now.Add(c.ttl)
	return fresh
}

func (c *Cache) waitForRefresh() {
	c.wg.Wait()
}
