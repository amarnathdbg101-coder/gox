package ratex

import (
	"math"
	"sync"
	"time"
)

// TokenBucket implements a thread-safe Token Bucket rate limiter.
type TokenBucket struct {
	mu       sync.Mutex
	rps      float64
	burst    float64
	tokens   float64
	lastSeen time.Time
}

// NewTokenBucket creates a new TokenBucket rate limiter.
func NewTokenBucket(rps float64, burst int) *TokenBucket {
	if rps <= 0 {
		rps = 10
	}
	if burst <= 0 {
		burst = 20
	}
	return &TokenBucket{
		rps:      rps,
		burst:    float64(burst),
		tokens:   float64(burst),
		lastSeen: time.Now(),
	}
}

// Allow reports whether 1 token is available.
func (tb *TokenBucket) Allow() bool {
	return tb.AllowN(1)
}

// AllowN reports whether n tokens are available and consumes them.
func (tb *TokenBucket) AllowN(n int) bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(tb.lastSeen).Seconds()
	tb.tokens = math.Min(tb.burst, tb.tokens+elapsed*tb.rps)
	tb.lastSeen = now

	needed := float64(n)
	if tb.tokens >= needed {
		tb.tokens -= needed
		return true
	}
	return false
}
