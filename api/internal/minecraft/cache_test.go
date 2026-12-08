package minecraft

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func onlineSample(count int, at time.Time) Status {
	maxPlayers := 20
	sampleAvail := true
	version := "26.2"
	proto := 776
	return Status{
		State:                 StateOnline,
		OnlinePlayers:         &count,
		MaxPlayers:            &maxPlayers,
		PlayerSampleAvailable: &sampleAvail,
		Players:               []Player{{Username: "MagicGN", UUID: "uuid-1"}},
		Version:               &version,
		ProtocolVersion:       &proto,
		CheckedAt:             at,
	}
}

func TestCacheFreshHitAndSWRRefresh(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	var calls atomic.Int32
	query := func(_ context.Context, _ string) Status {
		n := int(calls.Add(1))
		return onlineSample(n, clock.Now())
	}

	cache := NewCache(15*time.Second, query)
	cache.now = clock.Now

	first := cache.Get(context.Background(), "mc:25565")
	if first.Cached || first.Stale || *first.OnlinePlayers != 1 {
		t.Fatalf("first = %+v, want uncached fresh count 1", first)
	}

	// Within TTL: served from cache without probing.
	clock.Advance(10 * time.Second)
	second := cache.Get(context.Background(), "mc:25565")
	if !second.Cached || *second.OnlinePlayers != 1 || calls.Load() != 1 {
		t.Fatalf("second = %+v (calls=%d), want cached count 1", second, calls.Load())
	}

	// Past TTL (15s) but within 90s SWR window: returns cached immediately, triggers one background refresh.
	clock.Advance(10 * time.Second)
	third := cache.Get(context.Background(), "mc:25565")
	if !third.Cached || *third.OnlinePlayers != 1 {
		t.Fatalf("third = %+v, want immediate cached count 1 during SWR", third)
	}
	cache.waitForRefresh()

	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 after SWR refresh", calls.Load())
	}

	fourth := cache.Get(context.Background(), "mc:25565")
	if !fourth.Cached || *fourth.OnlinePlayers != 2 {
		t.Fatalf("fourth = %+v, want updated cached count 2", fourth)
	}
}

func TestCacheStaleFallbackAndCeiling(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	var probeUnavailable atomic.Bool
	query := func(_ context.Context, _ string) Status {
		if probeUnavailable.Load() {
			return Status{State: StateUnavailable, CheckedAt: clock.Now()}
		}
		return onlineSample(3, clock.Now())
	}

	cache := NewCache(15*time.Second, query)
	cache.now = clock.Now

	initial := cache.Get(context.Background(), "mc:25565")
	if initial.State != StateOnline {
		t.Fatalf("initial.State = %v, want online", initial.State)
	}

	// Transient unavailable within 90s preserves last usable status as stale.
	probeUnavailable.Store(true)
	clock.Advance(20 * time.Second)
	_ = cache.Get(context.Background(), "mc:25565")
	cache.waitForRefresh()

	stale := cache.Get(context.Background(), "mc:25565")
	if stale.State != StateOnline || !stale.Stale || !stale.Cached || *stale.OnlinePlayers != 3 {
		t.Fatalf("stale = %+v, want stale cached online count 3", stale)
	}

	// Once age exceeds 90s ceiling, blocking probe replaces stale data with unavailable.
	clock.Advance(80 * time.Second)
	expired := cache.Get(context.Background(), "mc:25565")
	if expired.State != StateUnavailable || expired.Stale {
		t.Fatalf("expired = %+v, want non-stale unavailable after 90s ceiling", expired)
	}
}

func TestCacheCancelledCallerDoesNotPoisonSharedStatus(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	query := func(ctx context.Context, _ string) Status {
		if ctx.Err() != nil {
			return Status{State: StateUnavailable, CheckedAt: clock.Now()}
		}
		return onlineSample(4, clock.Now())
	}

	cache := NewCache(15*time.Second, query)
	cache.now = clock.Now

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	got := cache.Get(cancelledCtx, "mc:25565")
	if got.State != StateOnline || *got.OnlinePlayers != 4 {
		t.Fatalf("got = %+v, want online count 4 even when caller ctx is cancelled", got)
	}
}

func TestCacheCoalescesConcurrentColdCallers(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})

	query := func(_ context.Context, _ string) Status {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return onlineSample(5, clock.Now())
	}

	cache := NewCache(15*time.Second, query)
	cache.now = clock.Now

	const workers = 6
	results := make([]Status, workers)
	var wg sync.WaitGroup
	wg.Add(workers)

	go func() {
		defer wg.Done()
		results[0] = cache.Get(context.Background(), "mc:25565")
	}()
	<-started

	for i := 1; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			results[idx] = cache.Get(context.Background(), "mc:25565")
		}(i)
	}

	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 coalesced probe", calls.Load())
	}
	for i, res := range results {
		if res.State != StateOnline || *res.OnlinePlayers != 5 {
			t.Fatalf("results[%d] = %+v, want online count 5", i, res)
		}
	}
}
