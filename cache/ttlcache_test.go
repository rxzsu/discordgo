package cache

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock is a controllable clock for cache tests: it replaces the
// cache's Now so expiry timing tests need no sleeps.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// ------------------------------------------------------------------------------------------------
// Basics
// ------------------------------------------------------------------------------------------------

func TestTTLCacheSetGetDelete(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute, JanitorInterval: -1})
	defer c.Close()

	if _, ok := c.Get("missing"); ok {
		t.Fatal("empty cache must miss")
	}
	c.Set("a", 1)
	v, ok := c.Get("a")
	if !ok || v != 1 {
		t.Fatalf("Get(a) = %v, %v", v, ok)
	}
	c.Set("a", 2) // overwrite
	if v, _ := c.Get("a"); v != 2 {
		t.Fatalf("overwrite did not stick: %v", v)
	}
	if c.Len() != 1 {
		t.Fatalf("Len = %d, want 1", c.Len())
	}
	if keys := c.Keys(); len(keys) != 1 || keys[0] != "a" {
		t.Fatalf("Keys = %v", keys)
	}
	if !c.Delete("a") {
		t.Fatal("Delete should report a removed entry")
	}
	if c.Delete("a") {
		t.Fatal("second Delete should report nothing removed")
	}
	if c.Len() != 0 {
		t.Fatalf("Len = %d after delete", c.Len())
	}

	m := c.Metrics()
	if m.Hits != 2 || m.Misses != 1 || m.Evictions != 1 {
		t.Fatalf("metrics = %+v", m)
	}
}

func TestTTLCacheExpiry(t *testing.T) {
	clk := newFakeClock()
	c := NewTTLCache(TTLCacheOptions[string, string]{TTL: time.Minute, Now: clk.Now, JanitorInterval: -1})
	defer c.Close()

	c.Set("k", "v")
	if _, ok := c.Get("k"); !ok {
		t.Fatal("fresh entry must hit")
	}
	clk.Advance(59 * time.Second)
	if _, ok := c.Get("k"); !ok {
		t.Fatal("entry must still be live at 59s")
	}
	clk.Advance(2 * time.Second)
	if _, ok := c.Get("k"); ok {
		t.Fatal("entry must be expired at 61s")
	}
	if c.Len() != 0 {
		t.Fatalf("expired entry not reclaimed: Len = %d", c.Len())
	}
	if m := c.Metrics(); m.Expired != 1 {
		t.Fatalf("expired counter = %d, want 1", m.Expired)
	}
}

func TestTTLCacheSetWithTTL(t *testing.T) {
	clk := newFakeClock()
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute, Now: clk.Now, JanitorInterval: -1})
	defer c.Close()

	c.SetWithTTL("short", 1, 10*time.Second)
	c.SetWithTTL("long", 2, time.Hour)
	clk.Advance(30 * time.Second)
	if _, ok := c.Get("short"); ok {
		t.Fatal("short entry must expire after 10s")
	}
	if _, ok := c.Get("long"); !ok {
		t.Fatal("long entry must survive 30s")
	}
}

func TestTTLCacheJitterBounds(t *testing.T) {
	clk := newFakeClock()
	c := NewTTLCache(TTLCacheOptions[string, int]{
		TTL:             100 * time.Millisecond,
		Jitter:          40 * time.Millisecond,
		Now:             clk.Now,
		JanitorInterval: -1,
	})
	defer c.Close()

	for i := 0; i < 50; i++ {
		c.Set(fmt.Sprintf("k%d", i), i)
	}
	// Inspect persisted expiries: each must be in [now+60ms, now+100ms].
	data, err := c.SaveJSON()
	if err != nil {
		t.Fatalf("SaveJSON: %v", err)
	}
	var entries []struct {
		Key       string    `json:"key"`
		Value     int       `json:"value"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("decoding snapshot: %v", err)
	}
	if len(entries) != 50 {
		t.Fatalf("saved %d entries, want 50", len(entries))
	}
	now := clk.Now()
	for _, e := range entries {
		remaining := e.ExpiresAt.Sub(now)
		if remaining < 60*time.Millisecond || remaining > 100*time.Millisecond {
			t.Fatalf("entry %q remaining TTL %v out of jitter bounds [60ms, 100ms]", e.Key, remaining)
		}
	}
}

func TestTTLCacheJanitorReclaims(t *testing.T) {
	clk := newFakeClock()
	c := NewTTLCache(TTLCacheOptions[string, int]{
		TTL:             20 * time.Millisecond,
		Now:             clk.Now,
		JanitorInterval: 10 * time.Millisecond,
	})
	defer c.Close()

	for i := 0; i < 10; i++ {
		c.Set(fmt.Sprintf("k%d", i), i)
	}
	clk.Advance(25 * time.Millisecond)
	// The janitor uses a real timer while the clock is fake; force one
	// sweep deterministically by calling the internal sweep.
	c.removeExpired()
	if c.Len() != 0 {
		t.Fatalf("Len = %d after janitor sweep, want 0", c.Len())
	}
	if m := c.Metrics(); m.Expired != 10 {
		t.Fatalf("expired counter = %d, want 10", m.Expired)
	}
}

func TestTTLCacheRealTimerJanitor(t *testing.T) {
	// A short real-time check that the janitor goroutine works end to end.
	c := NewTTLCache(TTLCacheOptions[string, int]{
		TTL:             30 * time.Millisecond,
		JanitorInterval: 10 * time.Millisecond,
	})
	defer c.Close()

	c.Set("k", 1)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && c.Len() > 0 {
		time.Sleep(5 * time.Millisecond)
	}
	if c.Len() != 0 {
		t.Fatalf("janitor did not reclaim: Len = %d", c.Len())
	}
}

func TestTTLCacheCloseIdempotent(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute})
	c.Set("k", 1)
	c.Close()
	c.Close() // must not panic
	// The cache remains usable: expired entries are reclaimed lazily.
	if v, ok := c.Get("k"); !ok || v != 1 {
		t.Fatalf("Get after Close = %v, %v", v, ok)
	}
}

func TestTTLCacheClear(t *testing.T) {
	var cleared []int
	c := NewTTLCache(TTLCacheOptions[int, string]{
		TTL:             time.Minute,
		JanitorInterval: -1,
		OnEvict: func(key int, value string, reason TTLCacheEvictReason) {
			if reason == TTLCacheEvictCleared {
				cleared = append(cleared, key)
			}
		},
	})
	defer c.Close()

	for i := 0; i < 5; i++ {
		c.Set(i, fmt.Sprintf("v%d", i))
	}
	c.Clear()
	if c.Len() != 0 {
		t.Fatalf("Len = %d after Clear", c.Len())
	}
	if len(cleared) != 5 {
		t.Fatalf("OnEvict cleared calls = %d, want 5", len(cleared))
	}
}

// ------------------------------------------------------------------------------------------------
// GetOrLoad (singleflight)
// ------------------------------------------------------------------------------------------------

func TestTTLCacheGetOrLoadSingleflight(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute, JanitorInterval: -1})
	defer c.Close()

	var loads atomic.Int64
	var arrivals atomic.Int64
	const callers = 10
	loader := func(_ context.Context, key string) (int, error) {
		loads.Add(1)
		// Block until every caller has entered GetOrLoad, so all of them
		// observe the in-flight call instead of racing the cache fill.
		// The grace sleep covers the gap between a caller incrementing
		// arrivals and actually taking the cache lock.
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) && arrivals.Load() < callers {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		return 42, nil
	}

	results := make([]int, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			arrivals.Add(1)
			results[i], errs[i] = c.GetOrLoad(context.Background(), "k", loader)
		}(i)
	}
	wg.Wait()

	for i := 0; i < callers; i++ {
		if errs[i] != nil {
			t.Fatalf("caller %d error: %v", i, errs[i])
		}
		if results[i] != 42 {
			t.Fatalf("caller %d got %d, want 42", i, results[i])
		}
	}
	if n := loads.Load(); n != 1 {
		t.Fatalf("loader ran %d times, want 1", n)
	}
	m := c.Metrics()
	if m.Loads != 1 || m.Waiters != callers-1 || m.Hits != 0 || m.Misses != callers {
		t.Fatalf("metrics = %+v, want Loads=1 Waiters=%d Misses=%d", m, callers-1, callers)
	}

	// Second call is served from cache.
	if v, err := c.GetOrLoad(context.Background(), "k", loader); err != nil || v != 42 {
		t.Fatalf("cached GetOrLoad = %v, %v", v, err)
	}
	if n := loads.Load(); n != 1 {
		t.Fatalf("loader ran %d times after cache hit, want 1", n)
	}
}

func TestTTLCacheGetOrLoadError(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute, JanitorInterval: -1})
	defer c.Close()

	wantErr := errors.New("boom")
	_, err := c.GetOrLoad(context.Background(), "k", func(context.Context, string) (int, error) {
		return 0, wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected loader error, got %v", err)
	}
	if _, ok := c.Get("k"); ok {
		t.Fatal("failed load must not be cached")
	}
	m := c.Metrics()
	if m.Loads != 1 || m.LoadErrors != 1 {
		t.Fatalf("metrics = %+v", m)
	}

	// A retry after the error runs the loader again.
	v, err := c.GetOrLoad(context.Background(), "k", func(context.Context, string) (int, error) {
		return 7, nil
	})
	if err != nil || v != 7 {
		t.Fatalf("retry = %v, %v", v, err)
	}
}

func TestTTLCacheGetOrLoadWaiterContextCancel(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute, JanitorInterval: -1})
	defer c.Close()

	release := make(chan struct{})
	// Guaranteed unblock of the leader goroutine even if the test exits
	// early through t.Fatalf.
	defer close(release)
	go func() {
		_, err := c.GetOrLoad(context.Background(), "k", func(context.Context, string) (int, error) {
			<-release
			return 1, nil
		})
		if err != nil {
			t.Errorf("leader error: %v", err)
		}
	}()
	// Wait until the leader registered its in-flight call.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		n := len(c.inflight)
		c.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.GetOrLoad(ctx, "k", func(context.Context, string) (int, error) {
		t.Error("cancelled waiter must not run the loader")
		return 0, nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestTTLCacheGetOrLoadLeaderContextCancel(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute, JanitorInterval: -1})
	defer c.Close()

	ctx, cancel := context.WithCancel(context.Background())
	_, err := c.GetOrLoad(ctx, "k", func(_ context.Context, _ string) (int, error) {
		cancel()
		<-ctx.Done()
		return 0, ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	// The in-flight call must be deregistered so a later load can run.
	if v, err := c.GetOrLoad(context.Background(), "k", func(context.Context, string) (int, error) {
		return 9, nil
	}); err != nil || v != 9 {
		t.Fatalf("post-cancel load = %v, %v", v, err)
	}
}

func TestTTLCacheLoaderPanic(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[string, int]{TTL: time.Minute, JanitorInterval: -1})
	defer c.Close()

	_, err := c.GetOrLoad(context.Background(), "k", func(context.Context, string) (int, error) {
		panic("kaboom")
	})
	var perr *TTLCacheLoaderPanicError
	if !errors.As(err, &perr) {
		t.Fatalf("expected *TTLCacheLoaderPanicError, got %v", err)
	}
	if !errors.Is(err, ErrTTLCacheLoaderPanicked) {
		t.Fatalf("error should unwrap to ErrTTLCacheLoaderPanicked: %v", err)
	}
	if c.Len() != 0 {
		t.Fatalf("panicked load must not be cached, Len = %d", c.Len())
	}
	// In-flight slot must be free again.
	c.mu.Lock()
	n := len(c.inflight)
	c.mu.Unlock()
	if n != 0 {
		t.Fatalf("in-flight map not cleaned: %d", n)
	}
}

// ------------------------------------------------------------------------------------------------
// Capacity and eviction hooks
// ------------------------------------------------------------------------------------------------

func TestTTLCacheMaxEntries(t *testing.T) {
	clk := newFakeClock()
	var evicted []string
	c := NewTTLCache(TTLCacheOptions[string, int]{
		TTL:             time.Minute,
		MaxEntries:      2,
		Now:             clk.Now,
		JanitorInterval: -1,
		OnEvict: func(key string, value int, reason TTLCacheEvictReason) {
			if reason == TTLCacheEvictCapacity {
				evicted = append(evicted, key)
			}
		},
	})
	defer c.Close()

	c.SetWithTTL("a", 1, 10*time.Second) // expires first
	c.SetWithTTL("b", 2, time.Hour)
	c.Set("c", 3) // over capacity: a is nearest expiry and gets evicted
	if c.Len() != 2 {
		t.Fatalf("Len = %d, want 2", c.Len())
	}
	if _, ok := c.Get("a"); ok {
		t.Fatal("a should have been evicted for capacity")
	}
	if _, ok := c.Get("b"); !ok {
		t.Fatal("b must remain")
	}
	if len(evicted) != 1 || evicted[0] != "a" {
		t.Fatalf("capacity evictions = %v, want [a]", evicted)
	}
}

func TestTTLCacheOnEvictReasons(t *testing.T) {
	type ev struct {
		key    string
		reason TTLCacheEvictReason
	}
	var events []ev
	c := NewTTLCache(TTLCacheOptions[string, int]{
		TTL:             time.Minute,
		JanitorInterval: -1,
		OnEvict: func(key string, _ int, reason TTLCacheEvictReason) {
			events = append(events, ev{key, reason})
		},
	})
	defer c.Close()

	c.Set("x", 1)
	c.Set("x", 2) // overwrite
	c.Delete("x") // deleted
	c.Clear()     // nothing left, no events
	want := []TTLCacheEvictReason{TTLCacheEvictOverwritten, TTLCacheEvictDeleted}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i, w := range want {
		if events[i].reason != w || events[i].key != "x" {
			t.Fatalf("event %d = %+v, want %s/x", i, events[i], w)
		}
	}
}

// ------------------------------------------------------------------------------------------------
// JSON persistence
// ------------------------------------------------------------------------------------------------

func TestTTLCacheSaveLoadJSON(t *testing.T) {
	clk := newFakeClock()
	src := NewTTLCache(TTLCacheOptions[string, int]{
		TTL:             time.Hour,
		Now:             clk.Now,
		JanitorInterval: -1,
	})
	src.Set("live", 1)
	src.SetWithTTL("dying", 2, 10*time.Second)
	clk.Advance(20 * time.Second) // "dying" is now expired

	data, err := src.SaveJSON()
	if err != nil {
		t.Fatalf("SaveJSON: %v", err)
	}
	var raw []map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decoding snapshot: %v", err)
	}
	if len(raw) != 1 {
		t.Fatalf("snapshot must skip expired entries, got %d", len(raw))
	}

	dst := NewTTLCache(TTLCacheOptions[string, int]{Now: clk.Now, JanitorInterval: -1})
	defer dst.Close()
	if err := dst.LoadJSON(data); err != nil {
		t.Fatalf("LoadJSON: %v", err)
	}
	if dst.Len() != 1 {
		t.Fatalf("Len after load = %d, want 1", dst.Len())
	}
	if v, ok := dst.Get("live"); !ok || v != 1 {
		t.Fatalf("Get(live) = %v, %v", v, ok)
	}
	// Remaining TTL preserved: entry saved at t0 with 1h TTL, 20s elapsed.
	clk.Advance(50 * time.Minute)
	if _, ok := dst.Get("live"); !ok {
		t.Fatal("loaded entry must keep its remaining TTL")
	}
	clk.Advance(15 * time.Minute)
	if _, ok := dst.Get("live"); ok {
		t.Fatal("loaded entry must expire once the original TTL elapsed")
	}

	if err := dst.LoadJSON([]byte("garbage")); err == nil {
		t.Fatal("expected error on garbage input")
	}
}

// ------------------------------------------------------------------------------------------------
// Concurrency
// ------------------------------------------------------------------------------------------------

func TestTTLCacheRace(t *testing.T) {
	c := NewTTLCache(TTLCacheOptions[int, int]{
		TTL:             10 * time.Millisecond,
		MaxEntries:      64,
		JanitorInterval: 5 * time.Millisecond,
	})
	defer c.Close()

	var wg sync.WaitGroup
	stop := make(chan struct{})
	time.AfterFunc(120*time.Millisecond, func() { close(stop) })

	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			i := 0
			for {
				select {
				case <-stop:
					return
				default:
				}
				key := (w*13 + i) % 100
				switch i % 5 {
				case 0:
					c.Set(key, i)
				case 1:
					_, _ = c.Get(key)
				case 2:
					_, _ = c.GetOrLoad(context.Background(), key, func(context.Context, int) (int, error) {
						return i, nil
					})
				case 3:
					c.Delete(key)
				default:
					_ = c.Metrics()
				}
				i++
			}
		}(w)
	}
	wg.Wait()
}

func TestTTLCacheRaceSaveLoad(t *testing.T) {
	clk := newFakeClock()
	c := NewTTLCache(TTLCacheOptions[int, int]{TTL: time.Hour, Now: clk.Now, JanitorInterval: -1})
	defer c.Close()

	var wg sync.WaitGroup
	done := make(chan struct{})
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			c.Set(i%16, i)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_, _ = c.Get(i % 16)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			data, err := c.SaveJSON()
			if err != nil {
				t.Errorf("SaveJSON: %v", err)
				return
			}
			scratch := NewTTLCache(TTLCacheOptions[int, int]{Now: clk.Now, JanitorInterval: -1})
			if err := scratch.LoadJSON(data); err != nil {
				t.Errorf("LoadJSON: %v", err)
				return
			}
			scratch.Close()
		}
		close(done)
	}()
	wg.Wait()
	<-done
}

// ------------------------------------------------------------------------------------------------
func TestTTLCacheExpiryRemovalReasons(t *testing.T) {
	clock := newFakeClock()
	var reasons []TTLCacheEvictReason
	cache := NewTTLCache(TTLCacheOptions[string, int]{
		TTL: time.Hour, MaxEntries: 1, JanitorInterval: -1, Now: clock.Now,
		OnEvict: func(_ string, _ int, reason TTLCacheEvictReason) {
			reasons = append(reasons, reason)
		},
	})
	t.Cleanup(cache.Close)
	expire := func() {
		cache.SetWithTTL("expired", 1, time.Second)
		clock.Advance(2 * time.Second)
	}
	expire()
	cache.Set("live", 2)
	cache.Set("next", 3)
	expire()
	cache.Get("expired")
	expire()
	if cache.Delete("expired") {
		t.Fatal("Delete reported an expired entry as live")
	}
	expire()
	_, err := cache.GetOrLoad(context.Background(), "expired", func(context.Context, string) (int, error) {
		return 5, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	expire()
	clock.Advance(time.Hour)
	cache.removeExpired()
	want := []TTLCacheEvictReason{
		TTLCacheEvictExpired, TTLCacheEvictCapacity, TTLCacheEvictCapacity,
		TTLCacheEvictExpired, TTLCacheEvictExpired, TTLCacheEvictExpired,
		TTLCacheEvictOverwritten, TTLCacheEvictExpired,
	}
	if !slices.Equal(reasons, want) {
		t.Fatalf("eviction reasons = %v, want %v", reasons, want)
	}
	if metrics := cache.Metrics(); metrics.Expired != 5 || metrics.Evictions != 2 {
		t.Fatalf("unexpected eviction counters: %+v", metrics)
	}
}

func TestTTLCacheLoadJSONRespectsCapacity(t *testing.T) {
	clock := newFakeClock()
	source := NewTTLCache(TTLCacheOptions[string, int]{Now: clock.Now, JanitorInterval: -1})
	t.Cleanup(source.Close)
	source.SetWithTTL("first", 1, time.Minute)
	source.SetWithTTL("second", 2, 2*time.Minute)
	source.SetWithTTL("third", 3, 3*time.Minute)
	snapshot, err := source.SaveJSON()
	if err != nil {
		t.Fatal(err)
	}
	cache := NewTTLCache(TTLCacheOptions[string, int]{MaxEntries: 2, Now: clock.Now, JanitorInterval: -1})
	t.Cleanup(cache.Close)
	cache.Set("old", 9)
	if err := cache.LoadJSON(snapshot); err != nil {
		t.Fatal(err)
	}
	if length := cache.Len(); length != 2 {
		t.Fatalf("restored %d entries, want 2", length)
	}
	for _, key := range []string{"second", "third"} {
		if _, ok := cache.Get(key); !ok {
			t.Errorf("restored cache is missing %q", key)
		}
	}
	cache.SetWithTTL("new", 4, 30*time.Second)
	if _, ok := cache.Get("new"); !ok {
		t.Fatal("cache evicted the new entry instead of an existing entry")
	}
	if _, ok := cache.Get("second"); ok {
		t.Fatal("cache retained the existing entry with earliest expiry")
	}
}

func BenchmarkTTLCacheCapacityChurn(b *testing.B) {
	for _, capacity := range []int{256, 4096, 16384} {
		b.Run(fmt.Sprint(capacity), func(b *testing.B) {
			cache := NewTTLCache(TTLCacheOptions[int, int]{TTL: time.Hour, MaxEntries: capacity})
			defer cache.Close()
			for i := range capacity {
				cache.Set(i, i)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				cache.Set(capacity+i, i)
			}
		})
	}
}

func BenchmarkTTLCacheParallelReadDuringChurn(b *testing.B) {
	const capacity = 4096
	cache := NewTTLCache(TTLCacheOptions[int, int]{TTL: time.Hour, MaxEntries: capacity})
	defer cache.Close()
	cache.SetWithTTL(0, 0, 2*time.Hour)
	for i := 1; i < capacity; i++ {
		cache.Set(i, i)
	}
	var next atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for i := 0; pb.Next(); i++ {
			if i%16 == 0 {
				key := capacity + int(next.Add(1))
				cache.Set(key, key)
			} else {
				cache.Get(0)
			}
		}
	})
}
