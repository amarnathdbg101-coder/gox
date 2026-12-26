package ratex

import (
	"sync"
	"time"
)

// SlidingWindowLog implements a precise sliding window log rate limiter per key.
// Useful for login brute-force prevention (e.g. max 5 failed logins per 15 minutes).
type SlidingWindowLog struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	logs        map[string][]time.Time
	lastCleanup time.Time
}

// NewSlidingWindow creates a new SlidingWindowLog rate limiter.
func NewSlidingWindow(maxRequests int, windowDuration time.Duration) *SlidingWindowLog {
	if maxRequests <= 0 {
		maxRequests = 5
	}
	if windowDuration <= 0 {
		windowDuration = 15 * time.Minute
	}
	return &SlidingWindowLog{
		limit:       maxRequests,
		window:      windowDuration,
		logs:        make(map[string][]time.Time),
		lastCleanup: time.Now(),
	}
}

// Allow reports whether key is allowed to proceed under sliding window limit.
func (sw *SlidingWindowLog) Allow(key string) bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-sw.window)

	// Bounded cleanup
	if now.Sub(sw.lastCleanup) >= sw.window {
		for k, timestamps := range sw.logs {
			valid := timestamps[:0]
			for _, t := range timestamps {
				if t.After(cutoff) {
					valid = append(valid, t)
				}
			}
			if len(valid) == 0 {
				delete(sw.logs, k)
			} else {
				sw.logs[k] = valid
			}
		}
		sw.lastCleanup = now
	}

	timestamps := sw.logs[key]
	valid := timestamps[:0]
	for _, t := range timestamps {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}

	if len(valid) >= sw.limit {
		sw.logs[key] = valid
		return false
	}

	valid = append(valid, now)
	sw.logs[key] = valid
	return true
}

// Reset clears recorded request logs for a key (e.g. on successful login).
func (sw *SlidingWindowLog) Reset(key string) {
	sw.mu.Lock()
	delete(sw.logs, key)
	sw.mu.Unlock()
}
