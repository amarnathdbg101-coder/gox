# `cachex` — 64-Shard $O(1)$ LRU + TTL Cache with Stampede Protection

A zero-dependency, generic in-memory cache built with **DSA/DAA principles** for high multi-core throughput, bounded memory, and zero cache stampedes.

---

## The Problem

1. **`sync.Map` & Plain Maps Leak Memory:** Go's `map` and `sync.Map` have **no TTL** and **no max-entry limit**, causing servers to grow until OOM crash.
2. **Single-Mutex LRU Bottleneck:** A classic LRU cache with one global `sync.Mutex` serializes all CPU cores on every read (because `Get` updates LRU order).
3. **Cache Stampede (Thundering Herd):** When a hot key expires, hundreds of concurrent requests miss the cache and hammer the database simultaneously.

## The Solution (DSA / DAA Inside)

- **64-Shard Partitioning (`hash & 63`):** Splits keys across 64 independent shards so multi-core reads/writes scale with **64x less lock contention**.
- **Intrusive Doubly Linked List + Hash Map:** $O(1)$ `Get`, $O(1)$ `Set`, and $O(1)$ LRU eviction — without extra `container/list.Element` heap allocations.
- **Bounded $O(1)$ TTL Sweep:** Lazy expiration on `Get` + bounded tail sweep on `Set` (`32` max entries per sweep) so latency never spikes.
- **Built-in Singleflight (`GetOrLoad`):** Deduplicates concurrent cache misses per key — `loader` runs only **once** and safely recovers panics.

---

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/amarnathdbg101-coder/gox/cachex"
)

func main() {
	// 1. Create a bounded 64-shard LRU + TTL cache
	cache := cachex.New[string, string](
		cachex.WithMaxEntries[string, string](10_000),
		cachex.WithDefaultTTL[string, string](5*time.Minute),
	)

	// 2. Basic Set / Get
	cache.Set("token:1", "abc-123")
	if val, ok := cache.Get("token:1"); ok {
		fmt.Println("Hit:", val)
	}

	// 3. Stampede-safe GetOrLoad (runs loader once even under 1,000 concurrent callers)
	user, err := cache.GetOrLoad(context.Background(), "user:42", time.Minute, func(ctx context.Context) (string, error) {
		return "Aman", nil
	})
	fmt.Println(user, err)

	// 4. Inspect HitRatio & Evictions
	fmt.Printf("Hit ratio: %.2f%%\n", cache.Stats().HitRatio()*100)
}
```

---

## API Reference

| Method / Option | Purpose |
| :--- | :--- |
| `cachex.New[K, V](opts...)` | Create a typed cache (`WithMaxEntries`, `WithDefaultTTL`, `WithOnEvict`) |
| `Set(key, val, ttl...)` | $O(1)$ insert/update (optional custom TTL; `0` = no expiry) |
| `Get(key) (V, bool)` | $O(1)$ lookup with lazy TTL expiry and LRU promotion |
| `GetOrLoad(ctx, key, ttl, loader)` | Stampede-safe Singleflight load + cache population (`ttl <= 0` uses `defaultTTL`) |
| `Delete(key)` / `Len()` / `Clear()` | Remove one key, count entries, or reset cache |
| `Stats()` | Lock-free `Hits`, `Misses`, `Evictions`, and `HitRatio()` |
