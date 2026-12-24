# resilx

Zero-dependency fault-tolerance and resilience library for Go (`github.com/amarnathdbg101-coder/gox/resilx`).

## Features & Highlights

- **Fluent Policy Pipeline (`NewPolicy`):** Fluent builder to compose `Bulkhead -> RateLimiter -> Retry -> CircuitBreaker` in 1 line.
- **Sliding-Window Circuit Breaker (`CircuitBreaker`):** Fixed-size $O(1)$ ring buffer tracking success/failure ratios with automatic/manual `Reset()` capabilities.
- **Token Bucket & 64-Shard Keyed Limiter (`KeyedLimiter`):** Low-contention rate limiting globally or per-tenant/per-API-key with `Cleanup(idleTTL)` support.
- **Shorthands (`Do`, `RetrySimple`):** `resilx.Do[T](ctx, cb, fn)` and `resilx.RetrySimple[T](ctx, 3, fn)` for quick ad-hoc resilience.
- **Exponential Backoff + Full Jitter:** Retries failed operations with full jitter (`[backoff/2, backoff]`) and `WithRetryIf` error predicates.
- **Bulkhead Pattern:** Limits concurrent executions (`ErrBulkheadFull`) with optional queue timeouts.

## Quick Start

### 1. Fluent Policy Builder Pipeline

```go
policy := resilx.NewPolicy[string]().
	WithBulkhead(16, 100*time.Millisecond).
	WithRateLimiter(50, 10).
	WithCircuitBreaker(resilx.NewCircuitBreaker(
		resilx.WithWindowSize(20),
		resilx.WithFailureThreshold(0.5, 10),
		resilx.WithOpenTimeout(15*time.Second),
	)).
	WithRetries(
		resilx.WithMaxAttempts(3),
		resilx.WithRetryBackoff(50*time.Millisecond, 2*time.Second),
	)

res, err := policy.Execute(ctx, func(ctx context.Context) (string, error) {
	return callExternalAPI(ctx)
})
```

### 2. Quick Shorthands & Circuit Breaker Reset

```go
// 1-line simple retry
val, err := resilx.RetrySimple(ctx, 3, func(ctx context.Context) (User, error) {
	return fetchUser(ctx)
})

// Manual breaker reset on admin/health trigger
cb.Reset()
```

## Typed Errors

- `ErrCircuitOpen`
- `ErrBulkheadFull`
- `ErrRateLimitExceeded`
