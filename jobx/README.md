# jobx

Zero-dependency, high-throughput in-process background job queue for Go (`github.com/amarnathdbg101-coder/gox/jobx`).

## Features & Highlights

- **Zero External Dependencies:** Built purely on standard Go concurrency primitives (`sync`, `sync/atomic`, `container/heap`, `context`).
- **Inline Tasks (`EnqueueFunc`):** Submit ad-hoc closure functions directly without manually registering job handlers.
- **Atomic Bulk Enqueue (`EnqueueBatch`):** Submit multiple jobs under a single lock acquisition with $O(N)$ efficiency.
- **Job Cancellation (`Cancel`):** Cancel and remove pending or delayed jobs by ID before execution.
- **Recurring Jobs (`Every`):** Schedule background jobs to repeat at fixed intervals (`q.Every(1*time.Minute, job)`).
- **Dual `O(log N)` Min-Heaps:** Priority-based ready queue (highest priority first, then FIFO) and event-driven delayed queue (wakes up via single `time.Timer`, zero busy polling).
- **Exponential Backoff + Jitter:** Retries failed jobs with full jitter (`[backoff/2, backoff]`) to protect downstream APIs from thundering herds.
- **Idempotency Deduplication:** Optional `IdempotencyKey` + `IdempotencyTTL` rejects duplicate submissions with `ErrDuplicateJob`.
- **Bounded Dead Letter Queue (DLQ):** Failed jobs exhausting retries move to a ring buffer with `DeadLetters()` inspection and `ReplayDLQ(id)`.
- **Panic Recovery & Graceful Shutdown:** Safe panic recovery (`PanicError`) and `Shutdown(ctx)` request draining.

## Quick Start

### 1. Basic Queue Setup & Inline Tasks

```go
q := jobx.NewQueue(
    jobx.WithWorkers(4),
    jobx.WithQueueCapacity(2048),
    jobx.WithBackoff(100*time.Millisecond, 10*time.Second),
)
q.Start()
defer q.Shutdown(context.Background())

// Enqueue an inline closure function directly
q.EnqueueFunc(func(ctx context.Context) error {
    return sendWelcomeEmail("student@example.com")
})
```

### 2. Priority, Delayed, Batch & Recurring Jobs

```go
// Enqueue batch of jobs
ids, err := q.EnqueueBatch(
    jobx.Job{Type: "export_pdf", Priority: 10},
    jobx.Job{Type: "export_pdf", Priority: 5},
)

// Cancel a pending job
q.Cancel(ids[1])

// Recurring job every 5 minutes
stopCron := q.Every(5*time.Minute, jobx.Job{Type: "cleanup_cache"})
defer stopCron()
```

## Typed Errors

Exposes explicit sentinel errors for `errors.Is`:
- `ErrQueueClosed`, `ErrQueueFull`, `ErrUnknownJobType`, `ErrDuplicateJob`, `ErrInvalidJob`, `ErrDeadLetterNotFound`
- `*PanicError` when a job handler panics
