# 🚀 `cachex` — High-Throughput Sharded LRU + TTL Cache

A zero-dependency, thread-safe in-memory cache for Go featuring **64-way power-of-2 sharding**, **TTL expiration**, **LRU eviction**, and **Singleflight cache stampede protection** (`github.com/amarnathdbg101-coder/gox/cachex`).

---

## 🧐 How It Works (Architecture)

```text
Incoming Request ──► [ FNV-1a Hash & 63 ] ──► Shard 0 to 63 (Isolated Mutex)
                                                     │
               ┌─────────────────────────────────────┴─────────────────────────────────────┐
               ▼                                                                           ▼
     [ LRU Doubly-Linked List ]                                                  [ TTL Lazy Expiration ]
      (O(1) Eviction on Overflow)                                              (O(1) Cleanup on Access/Sweep)
```

---

## 💻 Quick Start & Real-World Examples

### 1. Basic Set & Get (With TTL)
```go
// Create cache with default 5-minute TTL and max 10,000 entries
cache := cachex.New[string, string](
	cachex.WithDefaultTTL[string, string](5 * time.Minute),
	cachex.WithMaxEntries[string, string](10000),
)

cache.Set("session_123", "user_data_xyz")
val, found := cache.Get("session_123")
if found {
	fmt.Println("Cached value:", val)
}
```

### 2. Preventing Cache Stampedes (Singleflight `GetOrLoad`)
When a popular cache key expires, thousands of concurrent requests can hit your database simultaneously (Thundering Herd). `GetOrLoad` ensures the database loader runs **only once** while all concurrent requests share the result:
```go
user, err := cache.GetOrLoad(ctx, "user:42", 10*time.Minute, func(ctx context.Context) (User, error) {
	// This runs ONLY ONCE even if 500 requests call GetOrLoad simultaneously
	return db.FetchUserFromPostgres(ctx, 42)
})
```

---

## 📋 API Cheat Sheet

| Function / Method | Description | Example |
| :--- | :--- | :--- |
| `cachex.New(opts...)` | Creates sharded cache | `cachex.New[string, int]()` |
| `Cache.Get(key)` | O(1) lookup & hit tracking | `val, ok := c.Get("key")` |
| `Cache.Set(key, val, ttl...)` | O(1) insert with optional TTL | `c.Set("key", 100, 1*time.Minute)` |
| `Cache.GetOrLoad(ctx, key, ttl, fn)` | Singleflight loader (Stampede protection) | `c.GetOrLoad(ctx, "k", ttl, loader)` |
| `Cache.Has(key)` | Checks if key exists & valid | `exists := c.Has("key")` |
| `Cache.Delete(key)` | Removes key | `deleted := c.Delete("key")` |
| `Cache.Clear()` | Flushes entire cache | `c.Clear()` |
| `Cache.Stats()` | Returns Hits, Misses, Evictions | `stats := c.Stats()` |
