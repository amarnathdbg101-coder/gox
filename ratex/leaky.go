package ratex

import (
	"math"
	"sync"
	"time"
)

// LeakyBucket implements a thread-safe Leaky Bucket rate limiter for smooth traffic smoothing.
type LeakyBucket struct {
	mu       sync.Mutex
	capacity float64
	leakRate float64 // units per second
	water    float64
	lastLeak time.Time
}

// NewLeakyBucket creates a new LeakyBucket rate limiter.
func NewLeakyBucket(capacity int, leakRatePerSec float64) *LeakyBucket {
	if capacity <= 0 {
		capacity = 10
	}
	if leakRatePerSec <= 0 {
		leakRatePerSec = 5
	}
	return &LeakyBucket{
		capacity: float64(capacity),
		leakRate: leakRatePerSec,
		lastLeak: time.Now(),
	}
}

// Allow reports whether water can be added without overflowing the leaky bucket.
func (lb *LeakyBucket) Allow() bool {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(lb.lastLeak).Seconds()
	lb.water = math.Max(0, lb.water-elapsed*lb.leakRate)
	lb.lastLeak = now

	if lb.water+1 <= lb.capacity {
		lb.water++
		return true
	}
	return false
}
