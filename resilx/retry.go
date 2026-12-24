package resilx

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

type retryConfig struct {
	maxAttempts int
	baseBackoff time.Duration
	maxBackoff  time.Duration
	retryIf     func(error) bool
}

// RetryOption configures Retry behavior.
type RetryOption func(*retryConfig)

// WithMaxAttempts sets total attempts (initial try + retries). Default is 3.
func WithMaxAttempts(n int) RetryOption {
	return func(c *retryConfig) {
		if n > 0 {
			c.maxAttempts = n
		}
	}
}

// WithRetryBackoff sets base and max exponential backoff durations (default 50ms, 5s).
func WithRetryBackoff(base, max time.Duration) RetryOption {
	return func(c *retryConfig) {
		if base > 0 {
			c.baseBackoff = base
		}
		if max > 0 {
			c.maxBackoff = max
		}
	}
}

// WithRetryIf specifies whether an error is retryable.
// By default, context.Canceled, context.DeadlineExceeded, and ErrCircuitOpen are not retried.
func WithRetryIf(fn func(error) bool) RetryOption {
	return func(c *retryConfig) {
		if fn != nil {
			c.retryIf = fn
		}
	}
}

// Retry executes fn with capped exponential backoff and full jitter.
func Retry[T any](ctx context.Context, fn func(context.Context) (T, error), opts ...RetryOption) (T, error) {
	cfg := retryConfig{
		maxAttempts: 3,
		baseBackoff: 50 * time.Millisecond,
		maxBackoff:  5 * time.Second,
		retryIf: func(err error) bool {
			return !errors.Is(err, context.Canceled) &&
				!errors.Is(err, context.DeadlineExceeded) &&
				!errors.Is(err, ErrCircuitOpen)
		},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	var zero T
	var lastErr error
	for attempt := 1; attempt <= cfg.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		res, err := fn(ctx)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if attempt == cfg.maxAttempts || !cfg.retryIf(err) {
			break
		}

		delay := jitteredBackoff(attempt, cfg.baseBackoff, cfg.maxBackoff)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
	return zero, lastErr
}

// RetrySimple executes fn up to maxAttempts times with default exponential backoff.
func RetrySimple[T any](ctx context.Context, maxAttempts int, fn func(context.Context) (T, error)) (T, error) {
	return Retry(ctx, fn, WithMaxAttempts(maxAttempts))
}

func jitteredBackoff(attempt int, base, max time.Duration) time.Duration {
	shift := attempt - 1
	if shift > 30 {
		shift = 30
	}
	d := base << shift
	if d <= 0 || d > max {
		d = max
	}
	if d <= 1 {
		return d
	}
	half := d / 2
	return half + time.Duration(rand.Int64N(int64(d-half)+1))
}

// Bulkhead limits concurrent executions to isolate slow or failing dependencies.
type Bulkhead struct {
	sem     chan struct{}
	timeout time.Duration
}

// NewBulkhead creates a Bulkhead allowing up to maxConcurrent simultaneous calls.
// If waitTimeout > 0, callers wait up to waitTimeout for a slot before returning ErrBulkheadFull.
func NewBulkhead(maxConcurrent int, waitTimeout time.Duration) *Bulkhead {
	if maxConcurrent <= 0 {
		maxConcurrent = 1
	}
	return &Bulkhead{
		sem:     make(chan struct{}, maxConcurrent),
		timeout: waitTimeout,
	}
}

// Execute runs fn within the bulkhead's concurrency limit.
func (b *Bulkhead) Execute(ctx context.Context, fn func(context.Context) error) error {
	_, err := ExecuteBulkhead(ctx, b, func(c context.Context) (struct{}, error) {
		return struct{}{}, fn(c)
	})
	return err
}

// ExecuteBulkhead runs a typed fn within the bulkhead's concurrency limit.
func ExecuteBulkhead[T any](ctx context.Context, b *Bulkhead, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if b == nil {
		return fn(ctx)
	}

	if b.timeout <= 0 {
		select {
		case b.sem <- struct{}{}:
		default:
			return zero, ErrBulkheadFull
		}
	} else {
		timer := time.NewTimer(b.timeout)
		select {
		case b.sem <- struct{}{}:
			timer.Stop()
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
			return zero, ErrBulkheadFull
		}
	}

	defer func() { <-b.sem }()
	return fn(ctx)
}

// Policy composes Bulkhead, TokenBucket, CircuitBreaker, and Retry into a single execution pipeline.
type Policy[T any] struct {
	Bulkhead  *Bulkhead
	Limiter   *TokenBucket
	Breaker   *CircuitBreaker
	RetryOpts []RetryOption
}

// NewPolicy creates a Policy ready for fluent configuration.
func NewPolicy[T any]() Policy[T] {
	return Policy[T]{}
}

// WithBulkhead configures a Bulkhead concurrency limit on Policy.
func (p Policy[T]) WithBulkhead(maxConcurrent int, waitTimeout time.Duration) Policy[T] {
	p.Bulkhead = NewBulkhead(maxConcurrent, waitTimeout)
	return p
}

// WithRateLimiter configures a TokenBucket rate limiter on Policy.
func (p Policy[T]) WithRateLimiter(ratePerSec float64, burst int) Policy[T] {
	p.Limiter = NewTokenBucket(ratePerSec, burst)
	return p
}

// WithCircuitBreaker configures a CircuitBreaker on Policy.
func (p Policy[T]) WithCircuitBreaker(cb *CircuitBreaker) Policy[T] {
	p.Breaker = cb
	return p
}

// WithRetries configures Retry options on Policy.
func (p Policy[T]) WithRetries(opts ...RetryOption) Policy[T] {
	p.RetryOpts = append(p.RetryOpts, opts...)
	return p
}

// Execute runs fn through: Bulkhead -> RateLimiter -> Retry(CircuitBreaker(fn)).
func (p Policy[T]) Execute(ctx context.Context, fn func(context.Context) (T, error)) (T, error) {
	return ExecuteBulkhead(ctx, p.Bulkhead, func(bCtx context.Context) (T, error) {
		var zero T
		if p.Limiter != nil && !p.Limiter.Allow() {
			return zero, ErrRateLimitExceeded
		}
		if len(p.RetryOpts) > 0 {
			return Retry(bCtx, func(rCtx context.Context) (T, error) {
				return Execute(rCtx, p.Breaker, fn)
			}, p.RetryOpts...)
		}
		return Execute(bCtx, p.Breaker, fn)
	})
}
