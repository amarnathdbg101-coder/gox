# jobx

Zero-dependency, high-throughput in-process background job queue for Go (`github.com/amarnathdbg101-coder/gox/jobx`).

## The Problem

Backends frequently need to run asynchronous tasks—sending emails/OTPs, generating PDFs, delivering webhooks, or retrying failed API calls—without blocking HTTP request threads. Writing custom goroutine pools from scratch usually leads to:
- Unbounded goroutine spawning (OOM under load).
- Busy-wait polling loops instead of event-driven delayed scheduling.
- Missing retry backoff with jitter (causing thundering herds on downstream APIs).
- Duplicate job execution when clients retry requests.
- Lost failed jobs with no Dead Letter Queue (DLQ) inspection or replay.

## How `jobx` Solves It

- **Dual `O(log N)` Min-Heaps:** Separates `readyHeap` (ordered strictly by `Priority` descending, then FIFO sequence) and `delayedHeap` (ordered by `runAt` timestamp using a single `time.Timer` with zero busy polling).
- **Exponential Backoff + Jitter:** Failed jobs retry automatically with capped exponential backoff and jitter (`[backoff/2, backoff]`) to prevent thundering herds.
- **`O(1)` Idempotency Deduplication:** Optional `IdempotencyKey` + `IdempotencyTTL` rejects duplicate submissions with `ErrDuplicateJob`.
- **Bounded Ring-Buffer DLQ:** Jobs exhausting `MaxRetries` move to a fixed-capacity ring buffer with `DeadLetters()` inspection and `ReplayDLQ(id)`.
- **Panic Recovery & Graceful Shutdown:** Handler panics become `PanicError` and trigger retries/DLQ cleanly; `Shutdown(ctx)` drains active work safely.

## Quick Start

```go
q := jobx.NewQueue(
    jobx.WithWorkers(4),
    jobx.WithQueueCapacity(2048),
    jobx.WithBackoff(100*time.Millisecond, 10*time.Second),
    jobx.WithDLQCapacity(128),
)

q.Register("send_email", func(ctx context.Context, j jobx.Job) error {
    email := j.Payload.(string)
    return sendSMTP(ctx, email)
})

q.Start()
defer func() {
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    _ = q.Shutdown(ctx)
}()

// Enqueue high-priority or delayed jobs with idempotency
id, err := q.Enqueue(jobx.Job{
    Type:           "send_email",
    Payload:        "student@example.com",
    Priority:       10,
    MaxRetries:     3,
    Delay:          0,
    IdempotencyKey: "welcome-user-123",
    IdempotencyTTL: 10 * time.Minute,
})
```

## Typed Errors

- `ErrQueueClosed`, `ErrQueueFull`, `ErrUnknownJobType`, `ErrDuplicateJob`, `ErrInvalidJob`, `ErrDeadLetterNotFound`
- `*PanicError` when a job handler panics
