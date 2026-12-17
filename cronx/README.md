# `cronx` — Min-Heap Job & Cron Scheduler

A zero-dependency Go background job and cron scheduler built with **DSA/DAA** (`uint64` bitmask cron matching + `container/heap` Min-Heap) for high efficiency and safe production execution.

---

## The Problem

1. **Too Many Goroutines / Timers:** Naive `time.Ticker` loops spawn 1 goroutine and 1 timer per job.
2. **Overlapping Runs:** If a 1-minute job takes 90 seconds, two instances run at the same time and corrupt data.
3. **Silent Panics & Dropped Jobs:** A panic inside a background job crashes the whole app, and `SIGTERM` kills running jobs mid-flight.

## The Solution (DSA / DAA Inside)

- **Min-Heap Priority Queue ($O(\log N)$):** Uses **1 single `time.Timer`** and **1 scheduler goroutine** for any number of jobs.
- **Bitmask Cron Engine ($O(1)$ Field Match):** Parses `*/5 * * * *`, `@daily`, `@hourly`, `@every 10s` into `uint64` bitmasks for zero-allocation `Next()` calculations.
- **Overlap Guard (Default):** Lock-free `atomic.Bool` skips overlapping runs if the previous run is still active (`WithAllowConcurrent()` to opt out).
- **Retries + Panic Recovery + Graceful Drain:** Exponential backoff with jitter (`WithRetries`), panic isolation, and `Stop(ctx)` waiting for all active jobs to finish.

---

## Quick Start

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/amarnathdbg101-coder/gox/cronx"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	sched := cronx.New(cronx.WithLogger(logger))

	// 1. Standard 5-field cron with retries & timeout
	_ = sched.Add("daily-billing", "0 2 * * *", func(ctx context.Context) error {
		// Run billing job
		return nil
	}, cronx.WithRetries(3, 500*time.Millisecond), cronx.WithJobTimeout(5*time.Minute))

	// 2. Interval job (overlap-protected by default)
	_ = sched.Add("sync-cache", "@every 30s", func(ctx context.Context) error {
		return nil
	}, cronx.WithRunImmediately())

	sched.Start(context.Background())

	// Graceful drain on shutdown
	stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = sched.Stop(stopCtx)
}
```
