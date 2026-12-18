package resilx

import "errors"

var (
	// ErrCircuitOpen indicates the circuit breaker is open and fast-failing requests.
	ErrCircuitOpen = errors.New("resilx: circuit breaker is open")
	// ErrBulkheadFull indicates the bulkhead concurrency limit is reached.
	ErrBulkheadFull = errors.New("resilx: bulkhead capacity full")
	// ErrRateLimitExceeded indicates the token bucket rate limit was exceeded.
	ErrRateLimitExceeded = errors.New("resilx: rate limit exceeded")
)
