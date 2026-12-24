package aix

import (
	"strings"
	"sync"
	"time"
)

type keyState struct {
	key           string
	cooldownUntil time.Time
	failures      int
}

// KeyRotator manages multiple API keys with round-robin selection and per-key cooldowns.
// Useful for Gemini, OpenAI, Claude, Groq, Serper, or any multi-key API integration.
type KeyRotator struct {
	mu    sync.RWMutex
	keys  []*keyState
	idx   int
	nowFn func() time.Time
}

// NewKeyRotator creates a deduplicated KeyRotator from raw API keys.
func NewKeyRotator(rawKeys []string) *KeyRotator {
	seen := make(map[string]struct{}, len(rawKeys))
	states := make([]*keyState, 0, len(rawKeys))
	for _, k := range rawKeys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, exists := seen[k]; exists {
			continue
		}
		seen[k] = struct{}{}
		states = append(states, &keyState{key: k})
	}
	return &KeyRotator{
		keys:  states,
		nowFn: time.Now,
	}
}

// HasKeys reports whether at least one key is configured.
func (r *KeyRotator) HasKeys() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.keys) > 0
}

// KeyCount returns the total number of unique keys.
func (r *KeyRotator) KeyCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.keys)
}

// Next returns the next healthy key in round-robin order.
// If all keys are in cooldown, it returns the earliest-recovering key alongside ErrAllKeysExhausted
// so callers can choose whether to make a best-effort call or fail over.
func (r *KeyRotator) Next() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	n := len(r.keys)
	if n == 0 {
		return "", ErrNoProviders
	}

	now := r.nowFn()
	var earliest *keyState
	for i := 0; i < n; i++ {
		pos := (r.idx + i) % n
		ks := r.keys[pos]
		if !ks.cooldownUntil.After(now) {
			r.idx = (pos + 1) % n
			return ks.key, nil
		}
		if earliest == nil || ks.cooldownUntil.Before(earliest.cooldownUntil) {
			earliest = ks
		}
	}

	return earliest.key, ErrAllKeysExhausted
}

// MarkRateLimited puts key into cooldown for d duration (with exponential backoff on consecutive failures).
func (r *KeyRotator) MarkRateLimited(key string, d time.Duration) {
	if d <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ks := range r.keys {
		if ks.key == key {
			ks.failures++
			multiplier := 1 << min(ks.failures-1, 10)
			adjusted := d * time.Duration(multiplier)
			if adjusted > 24*time.Hour {
				adjusted = 24 * time.Hour
			}
			ks.cooldownUntil = r.nowFn().Add(adjusted)
			return
		}
	}
}

// MarkSuccess clears any cooldown and failure count for key.
func (r *KeyRotator) MarkSuccess(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ks := range r.keys {
		if ks.key == key {
			ks.failures = 0
			ks.cooldownUntil = time.Time{}
			return
		}
	}
}
