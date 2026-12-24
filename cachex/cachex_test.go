package cachex

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCacheSetGetTTLandDelete(t *testing.T) {
	c := New[string, int](WithDefaultTTL[string, int](40 * time.Millisecond))

	c.Set("a", 10)
	if v, ok := c.Get("a"); !ok || v != 10 {
		t.Fatalf("expected 10, got %d (ok=%v)", v, ok)
	}

	// Wait for TTL expiry
	time.Sleep(60 * time.Millisecond)
	if _, ok := c.Get("a"); ok {
		t.Fatal("expected key 'a' to expire after TTL")
	}

	c.Set("b", 20, time.Minute)
	if !c.Delete("b") || c.Delete("b") {
		t.Fatal("Delete behavior unexpected")
	}
}

func TestCacheLRUEvictionAndOnEvict(t *testing.T) {
	var evicted []string
	// maxEntries=64 -> 1 item per shard across 64 shards, so keys hitting same shard evict LRU!
	c := New[int, string](
		WithMaxEntries[int, string](64),
		WithDefaultTTL[int, string](0),
		WithOnEvict(func(k int, v string) {
			evicted = append(evicted, v)
		}),
	)

	// Force two keys onto shard 0 (64 & 63 == 0, 128 & 63 == 0)
	c.Set(64, "first")
	c.Set(128, "second")

	if _, ok := c.Get(64); ok {
		t.Fatal("expected key 64 to be evicted by LRU on shard 0")
	}
	if v, ok := c.Get(128); !ok || v != "second" {
		t.Fatalf("expected key 128 to remain, got %q (ok=%v)", v, ok)
	}
	if len(evicted) != 1 || evicted[0] != "first" {
		t.Fatalf("expected OnEvict 'first', got %v", evicted)
	}
}

func TestBatchOperationsAndPeekHasGetSet(t *testing.T) {
	c := New[string, int]()

	// MSet and MGet
	c.MSet(map[string]int{"k1": 10, "k2": 20})
	res := c.MGet("k1", "k2", "k3")
	if len(res) != 2 || res["k1"] != 10 || res["k2"] != 20 {
		t.Fatalf("MSet/MGet failed: %+v", res)
	}

	// Has and Peek
	if !c.Has("k1") || c.Has("k3") {
		t.Fatalf("Has failed")
	}
	val, ok := c.Peek("k2")
	if !ok || val != 20 {
		t.Fatalf("Peek failed: val=%d ok=%v", val, ok)
	}

	// GetSet
	oldVal, loaded := c.GetSet("k1", 100)
	if !loaded || oldVal != 10 {
		t.Fatalf("GetSet failed: oldVal=%d loaded=%v", oldVal, loaded)
	}
	if v, _ := c.Get("k1"); v != 100 {
		t.Fatalf("expected 100 after GetSet, got %d", v)
	}
}

func TestSweepIntervalAndClose(t *testing.T) {
	c := New[string, string](
		WithSweepInterval[string, string](20*time.Millisecond),
		WithDefaultTTL[string, string](30*time.Millisecond),
	)
	defer c.Close()

	c.Set("short", "expire-me")
	if !c.Has("short") {
		t.Fatal("expected short key to exist")
	}

	time.Sleep(80 * time.Millisecond)
	if c.Len() != 0 {
		t.Fatalf("expected background sweep to clean expired key, got Len=%d", c.Len())
	}
}

func TestCacheGetOrLoadSingleflight(t *testing.T) {
	c := New[string, string]()
	var loads atomic.Int32

	const callers = 25
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			val, err := c.GetOrLoad(context.Background(), "profile:1", time.Minute, func(ctx context.Context) (string, error) {
				loads.Add(1)
				time.Sleep(25 * time.Millisecond)
				return "aman", nil
			})
			if err != nil || val != "aman" {
				t.Errorf("GetOrLoad unexpected: val=%q err=%v", val, err)
			}
		}()
	}
	wg.Wait()

	if loads.Load() != 1 {
		t.Fatalf("expected loader to run once, ran %d times", loads.Load())
	}

	// Next call should be a fast cache hit
	if _, ok := c.Get("profile:1"); !ok {
		t.Fatal("expected cached value after GetOrLoad")
	}

	// Panic inside loader must return error, not crash
	_, err := c.GetOrLoad(context.Background(), "panic-key", time.Minute, func(ctx context.Context) (string, error) {
		panic("db down")
	})
	if err == nil {
		t.Fatal("expected error when loader panics")
	}
}

func TestCacheStatsAndClear(t *testing.T) {
	c := New[string, int]()
	c.Set("x", 1)
	_, _ = c.Get("x")       // hit
	_, _ = c.Get("missing") // miss

	st := c.Stats()
	if st.Hits != 1 || st.Misses != 1 || st.HitRatio() != 0.5 {
		t.Fatalf("unexpected stats: %+v", st)
	}

	c.Clear()
	if c.Len() != 0 {
		t.Fatalf("expected Len() == 0 after Clear(), got %d", c.Len())
	}

	// OnEvict calling c.Len() must NOT deadlock!
	var cbCache *Cache[int, string]
	var cbLen int
	cbCache = New[int, string](
		WithMaxEntries[int, string](64),
		WithOnEvict(func(k int, v string) {
			cbLen = cbCache.Len()
		}),
	)
	cbCache.Set(64, "a")
	cbCache.Set(128, "b")
	if cbLen != 1 {
		t.Fatalf("expected OnEvict callback to safely read Len()=1 without deadlock, got %d", cbLen)
	}
}

func BenchmarkCacheParallel(b *testing.B) {
	c := New[string, int](WithMaxEntries[string, int](10_000))
	keys := make([]string, 256)
	for i := range keys {
		keys[i] = fmt.Sprintf("key:%d", i)
		c.Set(keys[i], i)
	}

	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			k := keys[i&255]
			if i%5 == 0 {
				c.Set(k, i)
			} else {
				_, _ = c.Get(k)
			}
			i++
		}
	})
}
