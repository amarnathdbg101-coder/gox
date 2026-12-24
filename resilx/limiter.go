package resilx

import (
	"context"
	"sync"
	"time"
)

const limiterShardCount = 64

// TokenBucket is an O(1) thread-safe token bucket rate limiter.
type TokenBucket struct {
	mu       sync.Mutex
	rate     float64 // tokens per second
	burst    float64
	tokens   float64
	lastTime time.Time
	nowFn    func() time.Time
}

// NewTokenBucket creates a TokenBucket allowing ratePerSec tokens/sec with up to burst capacity.
func NewTokenBucket(ratePerSec float64, burst int) *TokenBucket {
	if ratePerSec <= 0 {
		ratePerSec = 1
	}
	if burst <= 0 {
		burst = 1
	}
	now := time.Now()
	return &TokenBucket{
		rate:     ratePerSec,
		burst:    float64(burst),
		tokens:   float64(burst),
		lastTime: now,
		nowFn:    time.Now,
	}
}

// Allow consumes 1 token if available.
func (tb *TokenBucket) Allow() bool {
	return tb.AllowN(1)
}

// AllowN consumes n tokens if available.
func (tb *TokenBucket) AllowN(n int) bool {
	if n <= 0 {
		return true
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := tb.nowFn()
	tb.refillLocked(now)
	need := float64(n)
	if tb.tokens >= need {
		tb.tokens -= need
		return true
	}
	return false
}

// Wait blocks until 1 token is available or ctx is canceled.
func (tb *TokenBucket) Wait(ctx context.Context) error {
	for {
		tb.mu.Lock()
		now := tb.nowFn()
		tb.refillLocked(now)
		if tb.tokens >= 1 {
			tb.tokens--
			tb.mu.Unlock()
			return nil
		}
		waitDur := time.Duration(((1 - tb.tokens) / tb.rate) * float64(time.Second))
		if waitDur < time.Millisecond {
			waitDur = time.Millisecond
		}
		tb.mu.Unlock()

		timer := time.NewTimer(waitDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (tb *TokenBucket) refillLocked(now time.Time) {
	if now.After(tb.lastTime) {
		elapsed := now.Sub(tb.lastTime).Seconds()
		tb.tokens += elapsed * tb.rate
		if tb.tokens > tb.burst {
			tb.tokens = tb.burst
		}
		tb.lastTime = now
	}
}

type keyedEntry struct {
	bucket   *TokenBucket
	lastSeen time.Time
}

type limiterShard struct {
	mu      sync.Mutex
	entries map[string]*keyedEntry
}

// KeyedLimiter manages per-key TokenBuckets across 64 FNV-1a shards for O(1) low-contention
// per-tenant, per-user, or per-API-key rate limiting.
type KeyedLimiter struct {
	shards     [limiterShardCount]limiterShard
	rate       float64
	burst      int
	idleTTL    time.Duration
	maxPerShrd int
}

// NewKeyedLimiter creates a 64-shard per-key rate limiter.
func NewKeyedLimiter(ratePerSec float64, burst int) *KeyedLimiter {
	kl := &KeyedLimiter{
		rate:       ratePerSec,
		burst:      burst,
		idleTTL:    15 * time.Minute,
		maxPerShrd: 4096,
	}
	for i := range kl.shards {
		kl.shards[i].entries = make(map[string]*keyedEntry)
	}
	return kl
}

// Allow checks and consumes 1 token for the given key.
func (kl *KeyedLimiter) Allow(key string) bool {
	if key == "" {
		return false
	}
	sh := &kl.shards[fnv1aShard(key)]
	now := time.Now()

	sh.mu.Lock()
	entry, ok := sh.entries[key]
	if !ok {
		if len(sh.entries) >= kl.maxPerShrd {
			for k, v := range sh.entries {
				if now.Sub(v.lastSeen) > kl.idleTTL {
					delete(sh.entries, k)
				}
			}
			if len(sh.entries) >= kl.maxPerShrd {
				for k := range sh.entries {
					delete(sh.entries, k)
					break
				}
			}
		}
		entry = &keyedEntry{
			bucket:   NewTokenBucket(kl.rate, kl.burst),
			lastSeen: now,
		}
		sh.entries[key] = entry
	} else {
		entry.lastSeen = now
	}
	bucket := entry.bucket
	sh.mu.Unlock()

	return bucket.Allow()
}

// Cleanup purges all key buckets that have been idle for longer than idleTTL.
func (kl *KeyedLimiter) Cleanup(idleTTL time.Duration) {
	if idleTTL <= 0 {
		idleTTL = kl.idleTTL
	}
	now := time.Now()
	for i := range kl.shards {
		sh := &kl.shards[i]
		sh.mu.Lock()
		for k, v := range sh.entries {
			if now.Sub(v.lastSeen) >= idleTTL {
				delete(sh.entries, k)
			}
		}
		sh.mu.Unlock()
	}
}

func fnv1aShard(key string) uint32 {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	var h uint32 = offset32
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= prime32
	}
	return h & (limiterShardCount - 1)
}
