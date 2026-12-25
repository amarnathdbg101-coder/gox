# 🛡️ `resilx` — Fault Tolerance & Resilience Toolkit

A zero-dependency fault-tolerance library for Go featuring **sliding-window circuit breakers**, **64-shard token bucket rate limiters**, **full-jitter exponential backoff retries**, and **bulkheads** (`github.com/amarnathdbg101-coder/gox/resilx`).

---

## 💻 Quick Start Guide

### 1. Fluent Policy Builder (Composing Resilience Pipeline)
```go
// Compose: Bulkhead -> RateLimiter -> Retry -> CircuitBreaker in 1 line
policy := resilx.NewPolicy[string]().
	WithBulkhead(16, 100 * time.Millisecond).
	WithRateLimiter(50, 10). // 50 req/sec, burst 10
	WithCircuitBreaker(resilx.NewCircuitBreaker(
		resilx.WithFailureThreshold(0.5, 10),
		resilx.WithOpenTimeout(15 * time.Second),
	)).
	WithRetries(
		resilx.WithMaxAttempts(3),
		resilx.WithRetryBackoff(50 * time.Millisecond, 2 * time.Second),
	)

// Execute external call safely through the policy pipeline
result, err := policy.Execute(ctx, func(ctx context.Context) (string, error) {
	return callUnstableAPI(ctx)
})
```

### 2. Simple Shorthand Retry (`RetrySimple`)
```go
user, err := resilx.RetrySimple(ctx, 3, func(ctx context.Context) (User, error) {
	return fetchUserData(ctx)
})
```

---

## 📋 API Cheat Sheet

| Function / Method | Description | Example |
| :--- | :--- | :--- |
| `resilx.NewCircuitBreaker(opts...)` | Sliding-window breaker | `cb := resilx.NewCircuitBreaker(resilx.WithWindowSize(20))` |
| `resilx.NewKeyedLimiter(rate, burst)` | 64-shard per-key limiter | `kl := resilx.NewKeyedLimiter(100, 10)` |
| `resilx.Retry(ctx, fn, opts...)` | Exponential retry with jitter | `resilx.Retry(ctx, fn, resilx.WithMaxAttempts(3))` |
| `resilx.NewBulkhead(max, timeout)` | Concurrency limiter | `bh := resilx.NewBulkhead(10, 50*time.Millisecond)` |
| `Policy.Execute(ctx, fn)` | Runs full resilience pipeline | `policy.Execute(ctx, fn)` |
