# resilx

Zero-dependency fault-tolerance and resilience library for Go (`github.com/amarnathdbg101-coder/gox/resilx`).

## The Problem

When a backend calls external services (LLMs like Gemini/OpenAI, payment gateways, Telegram, databases, or webhooks), one slow or failing dependency can cascade and take down the entire server:
- Retrying blindly without jitter creates thundering herds.
- Waiting on a dead service wastes threads and timeouts instead of failing fast.
- Unbounded concurrent calls exhaust memory and connection pools.

## How `resilx` Solves It

- **Sliding-Window Circuit Breaker (`CircuitBreaker`):** Uses a fixed-size `O(1)` ring buffer to track recent success/failure ratios and transition cleanly between `Closed`, `Open` (fast-fail with `ErrCircuitOpen`), and `HalfOpen` probe states.
- **Token Bucket & 64-Shard Keyed Limiter (`TokenBucket`, `KeyedLimiter`):** `O(1)` rate limiting globally or per-tenant/per-API-key across 64 `FNV-1a` shards.
- **Exponential Backoff + Jitter (`Retry`):** Capped exponential backoff with jitter (`[backoff/2, backoff]`) and `WithRetryIf` predicates.
- **Bulkhead (`Bulkhead`) & Composable `Policy[T]`:** Bounds concurrent executions (`ErrBulkheadFull`) and combines `Bulkhead -> RateLimiter -> Retry -> CircuitBreaker` in one call.

## Quick Start

```go
policy := resilx.Policy[string]{
    Bulkhead: resilx.NewBulkhead(16, 100*time.Millisecond),
    Limiter:  resilx.NewTokenBucket(50, 10),
    Breaker: resilx.NewCircuitBreaker(
        resilx.WithWindowSize(20),
        resilx.WithFailureThreshold(0.5, 10),
        resilx.WithOpenTimeout(15*time.Second),
    ),
    RetryOpts: []resilx.RetryOption{
        resilx.WithMaxAttempts(3),
        resilx.WithRetryBackoff(50*time.Millisecond, 2*time.Second),
    },
}

res, err := policy.Execute(ctx, func(ctx context.Context) (string, error) {
    return callExternalAPI(ctx)
})
```

## Typed Errors

- `ErrCircuitOpen`
- `ErrBulkheadFull`
- `ErrRateLimitExceeded`
