# `resilx` — Fault Tolerance & Resilience Pipeline

A zero-dependency fault-tolerance toolkit for Go featuring **sliding-window circuit breakers**, **64-shard token bucket rate limiters**, **full-jitter exponential backoff retries**, and **bulkhead concurrency limiters** (`github.com/amarnathdbg101-coder/gox/resilx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Composing Multi-Layer Policy Pipelines (`Policy`)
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

// Execute external call safely through the resilience pipeline
result, err := policy.Execute(ctx, func(ctx context.Context) (string, error) {
	return callExternalAPI(ctx)
})
```

### 2. Standalone Exponential Backoff Retry (`Retry`, `RetrySimple`)
```go
// Simple shorthand retry
user, err := resilx.RetrySimple(ctx, 3, func(ctx context.Context) (User, error) {
	return fetchUserData(ctx)
})

// Full-jitter exponential backoff retry with custom predicate
data, err := resilx.Retry(ctx, func(ctx context.Context) (Data, error) {
	return queryService(ctx)
},
	resilx.WithMaxAttempts(4),
	resilx.WithRetryBackoff(100*time.Millisecond, 5*time.Second),
	resilx.WithRetryIf(func(err error) bool {
		return errors.Is(err, io.ErrUnexpectedEOF)
	}),
)
```

### 3. Sliding-Window Circuit Breaker (`CircuitBreaker`)
```go
cb := resilx.NewCircuitBreaker(
	resilx.WithWindowSize(20),
	resilx.WithFailureThreshold(0.5, 10), // Open if >50% fails (min 10 calls)
	resilx.WithOpenTimeout(10 * time.Second),
)

res, err := cb.Execute(ctx, func() (any, error) {
	return callDatabase(ctx)
})
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `resilx.NewPolicy[T]()` | Constructs a composed multi-layer resilience pipeline for return type `T` |
| `Policy.Execute(ctx, fn)` | Executes callback through configured Bulkhead, Limiter, Retry, and CircuitBreaker |
| `resilx.NewCircuitBreaker(opts...)` | Constructs a sliding-window circuit breaker (`Closed`, `Open`, `HalfOpen`) |
| `CircuitBreaker.Execute(ctx, fn)` | Executes function protected by circuit breaker state |
| `resilx.NewRateLimiter(rps, burst)` | Constructs a token bucket rate limiter |
| `resilx.NewKeyedLimiter(rps, burst)` | Constructs a 64-shard per-key rate limiter for IP / UserID throttling |
| `resilx.NewBulkhead(max, timeout)` | Constructs a concurrency bulkhead limiting active parallel executions |
| `resilx.Retry(ctx, fn, opts...)` | Executes function with full-jitter exponential backoff retries |
| `resilx.RetrySimple(ctx, attempts, fn)` | One-line shorthand retry function |
| `resilx.WithMaxAttempts(n)` | Sets maximum retry attempts count |
| `resilx.WithRetryBackoff(min, max)` | Sets minimum and maximum backoff durations for retries |
| `resilx.WithFailureThreshold(ratio, minCalls)` | Sets failure percentage threshold for circuit breaker |
| `resilx.WithOpenTimeout(duration)` | Sets cool-down duration before circuit breaker transitions to Half-Open |
