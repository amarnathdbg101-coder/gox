# `cachex` — 64-Shard $O(1)$ LRU + TTL Cache with Stampede Protection

A zero-dependency, generic in-memory cache built with **DSA/DAA principles** for high multi-core throughput, bounded memory, and zero cache stampedes (`github.com/amarnathdbg101-coder/gox/cachex`).

---

## Features

- **64-Shard Partitioning (`hash & 63`):** Splits keys across 64 independent shards for 64x less lock contention under high concurrency.
- **Fast Type Branch Hashing:** Optimized hash paths for `string`, `int`, `int64`, `uint64`, `int32`, `uint32`, `uint`, and `byte` keys without reflection/string conversion allocations.
- **Intrusive Doubly-Linked List:** $O(1)$ `Get`, $O(1)$ `Set`, and $O(1)$ LRU eviction without extra `container/list.Element` heap allocations.
- **Stampede-Safe `GetOrLoad`:** Deduplicates concurrent cache misses per key via Singleflight — `loader` runs only once and recovers panics safely.
- **Batch Operations (`MGet` / `MSet`):** Multi-key batch lookup and batch population.
- **Inspection & Atomic Helpers (`Has`, `Peek`, `GetSet`):** `Has` and `Peek` read keys without modifying LRU positions; `GetSet` atomically swaps values.
- **Periodic Background Cleanup (`WithSweepInterval`):** Optional background sweep goroutine to clean abandoned expired entries across all shards (`cache.Close()` stops the sweep).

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
	// Create a 64-shard LRU + TTL cache with periodic background sweep
	cache := cachex.New[string, string](
		cachex.WithMaxEntries[string, string](10_000),
		cachex.WithDefaultTTL[string, string](5*time.Minute),
		cachex.WithSweepInterval[string, string](1*time.Minute),
	)
	defer cache.Close()

	// Basic Set / Get
	cache.Set("token:1", "abc-123")
	if val, ok := cache.Get("token:1"); ok {
		fmt.Println("Hit:", val)
	}

	// Batch Operations
	cache.MSet(map[string]string{"k1": "v1", "k2": "v2"})
	res := cache.MGet("k1", "k2")

	// Peek without updating LRU position
	val, exists := cache.Peek("k1")

	// Stampede-safe GetOrLoad (runs loader once under concurrent load)
	user, err := cache.GetOrLoad(context.Background(), "user:42", time.Minute, func(ctx context.Context) (string, error) {
		return "Aman", nil
	})
	fmt.Println(user, err)

	// Hit Ratio stats
	fmt.Printf("Hit ratio: %.2f%%\n", cache.Stats().HitRatio()*100)
}
```

---

## API Reference

| Method / Option | Purpose |
| :--- | :--- |
| `cachex.New[K, V](opts...)` | Create a typed cache (`WithMaxEntries`, `WithDefaultTTL`, `WithSweepInterval`, `WithOnEvict`) |
| `Set(key, val, ttl...)` | $O(1)$ insert/update (optional custom TTL; `0` = no expiry) |
| `Get(key) (V, bool)` | $O(1)$ lookup with lazy TTL expiry and LRU promotion |
| `Peek(key)` / `Has(key)` | Lookup key or check existence without updating LRU position |
| `GetSet(key, newVal)` | Atomic value swap returning previous value |
| `MGet(keys...)` / `MSet(items)` | Batch lookup and batch insert |
| `GetOrLoad(ctx, key, ttl, loader)` | Stampede-safe Singleflight load + cache population |
| `Delete(key)` / `Len()` / `Clear()` | Remove one key, count entries, or reset cache |
| `Close()` | Stop background sweep goroutine |
| `Stats()` | Lock-free `Hits`, `Misses`, `Evictions`, and `HitRatio()` |
