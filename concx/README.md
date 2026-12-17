# `concx` — High-Throughput, Leak-Free Go Concurrency Toolkit

A zero-dependency concurrency library built with **DSA/DAA principles** for high throughput, bounded resource usage, and panic-safe goroutines.

---

## The Problem

1. **Unbounded Goroutines:** Launching `go func()` in a loop crashes servers with OOM or CPU thrashing under load.
2. **Channel Contention:** Feeding slice indices through a `chan int` acquires/releases an internal channel mutex on every single item.
3. **Silent Worker Panics:** A panic inside any goroutine crashes the entire Go process.
4. **Cache Stampede (Thundering Herd):** 1,000 concurrent requests for an uncached key hit the database 1,000 times simultaneously.
5. **Shutdown Chaos:** Closing the database before stopping background workers or HTTP servers causes dropped writes.

## The Solution (DSA / DAA Inside)

- **`Map` & `ForEach` (Lock-Free Atomic Work-Stealing):** Uses an `atomic.Int64` cursor + index-partitioned slice writes (`O(N)` time, `O(W)` goroutines, **zero channel/mutex contention**).
- **`Group` (Structured Concurrency):** Bounded `WithLimit(n)` semaphore, `WithCollectAllErrors()`, and automatic panic recovery (`*PanicError`).
- **`Flight[K, V]` (Singleflight Deduplication):** Hash map + `WaitGroup` in `O(1)` — only 1 goroutine executes `fn` per key while all concurrent callers share the result.
- **`Batch[T]` (Streaming Size + Timer Batcher):** Groups streaming items by `maxSize` or `maxWait` for high-throughput DB bulk inserts.
- **`Semaphore` & `Shutdown` (LIFO Stack):** Context-aware `Acquire(ctx)` and reverse-order (`LIFO`) graceful shutdown hooks.

---

## Quick Start

### 1. Parallel Slice Processing (`Map` / `ForEach`)

```go
results, err := concx.Map(ctx, userIDs, 8, func(ctx context.Context, id int64) (User, error) {
	return fetchUser(ctx, id)
})
```

### 2. Bounded `Group`

```go
g, gctx := concx.NewGroup(ctx, concx.WithLimit(5))
for _, url := range urls {
	url := url
	g.Go(func(ctx context.Context) error {
		return checkURL(gctx, url)
	})
}
if err := g.Wait(); err != nil {
	log.Println("task failed:", err)
}
```

### 3. Singleflight (Stop Cache Stampede)

```go
var flight concx.Flight[string, User]

user, shared, err := flight.Do(ctx, "user:42", func(ctx context.Context) (User, error) {
	return loadUserFromDB(ctx, 42) // Runs only ONCE even if 500 callers arrive together
})
```

### 4. Streaming `Batch` + LIFO `Shutdown`

```go
for batch := range concx.Batch(ctx, eventsCh, 100, 200*time.Millisecond) {
	insertBatch(ctx, batch)
}

sd := concx.NewShutdown()
sd.Register("db", func(ctx context.Context) error { return db.Close() })
sd.Register("http", func(ctx context.Context) error { return srv.Shutdown(ctx) })
// On Ctrl+C / SIGTERM: closes "http" first, then "db" (LIFO!)
_ = sd.WaitForSignal(ctx, 10*time.Second)
```
