package ratex

import (
	"sync"
	"time"
)

const numShards = 64

type keyedShard struct {
	mu          sync.Mutex
	buckets     map[string]*TokenBucket
	lastCleanup time.Time
}

// KeyedLimiter implements a 64-shard per-key Token Bucket rate limiter (e.g. for IP / UserID throttling).
type KeyedLimiter struct {
	shards [numShards]keyedShard
	rps    float64
	burst  int
	ttl    time.Duration
}

// NewKeyedLimiter creates a 64-shard per-key Token Bucket rate limiter.
func NewKeyedLimiter(rps float64, burst int, ttl ...time.Duration) *KeyedLimiter {
	if rps <= 0 {
		rps = 10
	}
	if burst <= 0 {
		burst = 20
	}
	t := 5 * time.Minute
	if len(ttl) > 0 && ttl[0] > 0 {
		t = ttl[0]
	}

	kl := &KeyedLimiter{
		rps:   rps,
		burst: burst,
		ttl:   t,
	}

	now := time.Now()
	for i := range kl.shards {
		kl.shards[i].buckets = make(map[string]*TokenBucket)
		kl.shards[i].lastCleanup = now
	}
	return kl
}

// Allow reports whether key is allowed under per-key rate limit.
func (kl *KeyedLimiter) Allow(key string) bool {
	shard := &kl.shards[fnv1a32(key)&(numShards-1)]
	now := time.Now()

	shard.mu.Lock()
	if now.Sub(shard.lastCleanup) >= kl.ttl {
		for k, b := range shard.buckets {
			b.mu.Lock()
			idle := now.Sub(b.lastSeen) >= kl.ttl
			b.mu.Unlock()
			if idle {
				delete(shard.buckets, k)
			}
		}
		shard.lastCleanup = now
	}

	b, ok := shard.buckets[key]
	if !ok {
		b = NewTokenBucket(kl.rps, kl.burst)
		shard.buckets[key] = b
	}
	shard.mu.Unlock()

	return b.Allow()
}

func fnv1a32(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}
