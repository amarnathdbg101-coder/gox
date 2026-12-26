# `jobx` — High-Performance Priority Job Queue & Worker Pool

A zero-dependency, in-process priority and delayed background job engine for Go featuring exponential backoff retries, idempotency deduplication, and dead-letter queues (`github.com/amarnathdbg101-coder/gox/jobx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Inline Closure Task Dispatch (`EnqueueFunc`)
```go
// 1. Initialize queue with 4 worker goroutines
q := jobx.NewQueue(jobx.WithWorkers(4))
q.Start()
defer q.Shutdown(context.Background())

// 2. Enqueue non-blocking inline background task
jobID, err := q.EnqueueFunc(func(ctx context.Context) error {
	fmt.Println("Processing background email notification...")
	return nil
})
```

### 2. Priority & Delayed Job Scheduling (`Enqueue`)
```go
// Register job handler type
q.Register("charge_card", func(ctx context.Context, job jobx.Job) error {
	amount := job.Payload.(float64)
	return paymentGateway.Charge(amount)
})

// Enqueue with Priority, Delay, and Retries
_, _ = q.Enqueue(jobx.Job{
	Type:       "charge_card",
	Payload:    99.99,
	Priority:   10,               // Higher priority executes first
	Delay:      5 * time.Minute,  // Delayed execution
	MaxRetries: 3,                // Exponential backoff retries
})
```

### 3. Graceful Drain & Job Cancellation (`Cancel`, `Shutdown`)
```go
// Cancel pending job before execution
canceled := q.Cancel(jobID)

// Graceful drain waiting for active jobs to finish
shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
err := q.Shutdown(shutdownCtx)
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `jobx.NewQueue(opts...)` | Constructs background job queue instance |
| `Queue.Start()` | Launches background worker goroutines |
| `Queue.Register(jobType, handler)` | Registers handler callback for custom job type |
| `Queue.EnqueueFunc(fn)` | Enqueues inline closure task |
| `Queue.Enqueue(job)` | Submits structured job with Priority, Delay, MaxRetries |
| `Queue.Cancel(jobID)` | Cancels pending job returning boolean status |
| `Queue.Shutdown(ctx)` | Gracefully drains running workers within context deadline |
| `Queue.Stats()` | Returns current queue metrics (`Pending`, `Running`, `Completed`, `Failed`) |
| `jobx.WithWorkers(n)` | Configures background worker goroutines count |
| `jobx.WithMaxQueueSize(n)` | Configures buffered queue capacity limit |
