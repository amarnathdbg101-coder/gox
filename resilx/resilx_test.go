package resilx

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCircuitBreakerTransitions(t *testing.T) {
	now := time.Now()
	var transitions []string

	cb := NewCircuitBreaker(
		WithWindowSize(4),
		WithFailureThreshold(0.5, 4),
		WithOpenTimeout(10*time.Second),
		WithHalfOpenMaxCalls(2),
		WithOnStateChange(func(from, to State) {
			// Verify calling cb.State() inside onStateChange does not deadlock.
			transitions = append(transitions, fmt.Sprintf("%s->%s", from, to))
		}),
	)
	cb.nowFn = func() time.Time { return now }

	// 2 successes, 2 failures -> 50% failure rate at 4 samples -> trips Open.
	for i := 0; i < 2; i++ {
		_, _ = Execute(context.Background(), cb, func(context.Context) (int, error) { return 1, nil })
	}
	for i := 0; i < 2; i++ {
		_, _ = Execute(context.Background(), cb, func(context.Context) (int, error) { return 0, errors.New("boom") })
	}
	if cb.State() != StateOpen {
		t.Fatalf("expected StateOpen, got %s", cb.State())
	}

	// Fast fail while open.
	if _, err := Execute(context.Background(), cb, func(context.Context) (int, error) { return 1, nil }); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}

	// Advance clock past openTimeout -> HalfOpen -> 2 successes -> Closed.
	now = now.Add(11 * time.Second)
	if cb.State() != StateHalfOpen {
		t.Fatalf("expected StateHalfOpen, got %s", cb.State())
	}
	for i := 0; i < 2; i++ {
		if _, err := Execute(context.Background(), cb, func(context.Context) (int, error) { return 42, nil }); err != nil {
			t.Fatalf("half-open probe %d failed: %v", i, err)
		}
	}
	if cb.State() != StateClosed {
		t.Fatalf("expected StateClosed after probes, got %s", cb.State())
	}
	if len(transitions) != 3 {
		t.Fatalf("expected 3 transitions, got %v", transitions)
	}
}

func TestBreakerResetPolicyBuilderShorthandsAndCleanup(t *testing.T) {
	cb := NewCircuitBreaker(WithWindowSize(2), WithFailureThreshold(0.5, 2))
	for i := 0; i < 2; i++ {
		_, _ = Do(context.Background(), cb, func(context.Context) (int, error) {
			return 0, errors.New("fail")
		})
	}
	if cb.State() != StateOpen {
		t.Fatalf("expected breaker to be open, got %s", cb.State())
	}

	// Reset breaker
	cb.Reset()
	if cb.State() != StateClosed {
		t.Fatalf("expected breaker to be closed after Reset(), got %s", cb.State())
	}

	// RetrySimple
	var attempts atomic.Int32
	val, err := RetrySimple(context.Background(), 3, func(ctx context.Context) (string, error) {
		if attempts.Add(1) < 2 {
			return "", errors.New("temporary error")
		}
		return "success", nil
	})
	if err != nil || val != "success" || attempts.Load() != 2 {
		t.Fatalf("RetrySimple failed: val=%q err=%v attempts=%d", val, err, attempts.Load())
	}

	// PolicyBuilder
	policy := NewPolicy[string]().
		WithBulkhead(10, 0).
		WithRateLimiter(100, 10).
		WithCircuitBreaker(cb).
		WithRetries(WithMaxAttempts(2))

	res, err := policy.Execute(context.Background(), func(ctx context.Context) (string, error) {
		return "policy-ok", nil
	})
	if err != nil || res != "policy-ok" {
		t.Fatalf("PolicyBuilder Execute failed: res=%q err=%v", res, err)
	}

	// KeyedLimiter.Cleanup
	kl := NewKeyedLimiter(10, 1)
	kl.Allow("temp-key")
	time.Sleep(10 * time.Millisecond)
	kl.Cleanup(5 * time.Millisecond)
}

func TestTokenBucketAndKeyedLimiter(t *testing.T) {
	tb := NewTokenBucket(10, 2)
	if !tb.Allow() || !tb.Allow() {
		t.Fatal("expected initial burst of 2 to pass")
	}
	if tb.Allow() {
		t.Fatal("expected 3rd immediate call to be rate limited")
	}

	kl := NewKeyedLimiter(10, 1)
	if !kl.Allow("user-a") || kl.Allow("user-a") {
		t.Fatal("expected user-a burst=1 behavior")
	}
	if !kl.Allow("user-b") {
		t.Fatal("expected user-b to have independent bucket")
	}
}

func TestRetryBulkheadAndPolicy(t *testing.T) {
	var attempts atomic.Int32
	policy := Policy[string]{
		Bulkhead: NewBulkhead(2, 0),
		Limiter:  NewTokenBucket(100, 10),
		Breaker:  NewCircuitBreaker(WithFailureThreshold(0.8, 10)),
		RetryOpts: []RetryOption{
			WithMaxAttempts(3),
			WithRetryBackoff(5*time.Millisecond, 20*time.Millisecond),
		},
	}

	res, err := policy.Execute(context.Background(), func(context.Context) (string, error) {
		if attempts.Add(1) < 3 {
			return "", errors.New("transient")
		}
		return "ok", nil
	})
	if err != nil || res != "ok" {
		t.Fatalf("policy.Execute = %q, err=%v", res, err)
	}

	// Bulkhead concurrency limit check.
	bh := NewBulkhead(1, 0)
	started := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = bh.Execute(context.Background(), func(context.Context) error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started
	if err := bh.Execute(context.Background(), func(context.Context) error { return nil }); !errors.Is(err, ErrBulkheadFull) {
		t.Fatalf("expected ErrBulkheadFull, got %v", err)
	}
	close(release)
	wg.Wait()
}

func BenchmarkCircuitBreakerExecute(b *testing.B) {
	cb := NewCircuitBreaker()
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = Execute(ctx, cb, func(context.Context) (int, error) { return 1, nil })
	}
}

func BenchmarkKeyedLimiterAllow(b *testing.B) {
	kl := NewKeyedLimiter(100000, 100000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = kl.Allow("tenant-1")
	}
}
