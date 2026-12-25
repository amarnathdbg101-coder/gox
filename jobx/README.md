# ⚙️ `jobx` — High-Performance Background Job Queue

A zero-dependency, in-process **priority and delayed background job engine** for Go featuring exponential backoff retries, idempotency deduplication, and dead-letter queues (`github.com/amarnathdbg101-coder/gox/jobx`).

---

## 💻 Quick Start Guide

### 1. Inline Background Tasks (`EnqueueFunc`)
```go
// 1. Initialize queue with 4 worker goroutines
q := jobx.NewQueue(jobx.WithWorkers(4))
q.Start()
defer q.Shutdown(context.Background())

// 2. Enqueue an ad-hoc background task (non-blocking)
_, err := q.EnqueueFunc(func(ctx context.Context) error {
	fmt.Println("Processing background email dispatch...")
	return nil
})
```

### 2. Priority & Delayed Scheduling
```go
// Register a custom job type handler
q.Register("charge_card", func(ctx context.Context, job jobx.Job) error {
	amount := job.Payload.(float64)
	return gateway.Charge(amount)
})

// Enqueue with Priority and Delay
_, _ = q.Enqueue(jobx.Job{
	Type:     "charge_card",
	Payload:  99.99,
	Priority: 10, // Higher priority runs first
	Delay:    5 * time.Minute, // Runs after 5 minutes
	MaxRetries: 3,
})
```

---

## 📋 API Cheat Sheet

| Function / Method | Description | Example |
| :--- | :--- | :--- |
| `jobx.NewQueue(opts...)` | Constructs background queue | `q := jobx.NewQueue(jobx.WithWorkers(8))` |
| `Queue.Start()` | Launches worker goroutines | `q.Start()` |
| `Queue.EnqueueFunc(fn)` | Enqueues inline closure | `q.EnqueueFunc(fn)` |
| `Queue.Enqueue(job)` | Submits structured job | `q.Enqueue(Job{Type: "task", ...})` |
| `Queue.Cancel(jobID)` | Cancels pending job | `q.Cancel("job-123")` |
| `Queue.Shutdown(ctx)` | Graceful drain | `q.Shutdown(context.Background())` |
