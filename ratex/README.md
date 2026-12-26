# `ratex` — Multi-Strategy Rate Limiter Engine

A zero-dependency standalone rate limiting engine for Go featuring **Sliding Window Log**, **Token Bucket**, **Leaky Bucket**, and **64-Shard Keyed Throttling** (`github.com/amarnathdbg101-coder/gox/ratex`).

---

## 🚀 Complete Feature & Method Reference

### 1. Sliding Window Log (`NewSlidingWindow`)
```go
// Precise moving-window rate limiter (e.g. max 5 failed logins per 15 minutes)
sw := ratex.NewSlidingWindow(5, 15*time.Minute)

if !sw.Allow(userIP) {
	return errors.New("too many failed login attempts, please try again in 15 minutes")
}

// Reset log on successful login
sw.Reset(userIP)
```

### 2. Standalone Token Bucket & Leaky Bucket (`NewTokenBucket`, `NewLeakyBucket`)
```go
// Token Bucket for outbound third-party API calls (10 rps, burst 20)
tb := ratex.NewTokenBucket(10, 20)
if tb.Allow() {
	callOpenAIAPI()
}

// Leaky Bucket for smoothing traffic spikes
lb := ratex.NewLeakyBucket(10, 5.0) // 10 capacity, 5 units leak rate/sec
if lb.Allow() {
	processBackgroundJob()
}
```

### 3. 64-Shard Per-Key Limiter (`NewKeyedLimiter`)
```go
// 64-shard per-key rate limiter for UserID / IP throttling
kl := ratex.NewKeyedLimiter(10, 20, 5*time.Minute)

if !kl.Allow("user_12345") {
	return errors.New("rate limit exceeded for user")
}
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `ratex.NewSlidingWindow(max, window)` | Creates a sliding window log rate limiter per key |
| `SlidingWindowLog.Allow(key)` | Reports whether key is allowed under sliding window limit |
| `SlidingWindowLog.Reset(key)` | Clears recorded timestamps for a key |
| `ratex.NewTokenBucket(rps, burst)` | Creates a standalone Token Bucket rate limiter |
| `TokenBucket.Allow()` / `AllowN(n)` | Reports whether token(s) are available and consumes them |
| `ratex.NewLeakyBucket(capacity, leakRate)` | Creates a Leaky Bucket rate limiter for smooth traffic processing |
| `LeakyBucket.Allow()` | Reports whether water can be added without overflowing leaky bucket |
| `ratex.NewKeyedLimiter(rps, burst, ttl...)` | Creates a 64-shard per-key Token Bucket rate limiter |
| `KeyedLimiter.Allow(key)` | Reports whether key is allowed under per-key rate limit |
