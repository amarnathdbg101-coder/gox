package cachex

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

const (
	numShards     = 64 // Power-of-2 shards: O(1) bitmask (hash & 63) for low lock contention
	sweepBatchMax = 32 // Bounded O(1) expired-entry cleanup per sweep
)

// Stats cache performance metrics track karta hai lock-free atomic counters ke saath.
type Stats struct {
	Hits      int64
	Misses    int64
	Evictions int64
}

// HitRatio cache hit percentage (0.0 to 1.0) return karta hai.
func (s Stats) HitRatio() float64 {
	total := s.Hits + s.Misses
	if total == 0 {
		return 0
	}
	return float64(s.Hits) / float64(total)
}

type cacheConfig[K comparable, V any] struct {
	maxEntries    int
	defaultTTL    time.Duration
	sweepInterval time.Duration
	onEvict       func(key K, val V)
}

// Option Cache configuration customize karta hai.
type Option[K comparable, V any] func(*cacheConfig[K, V])

// WithMaxEntries cache me max entries limit set karta hai (default: 10,000; 0 = unlimited).
func WithMaxEntries[K comparable, V any](n int) Option[K, V] {
	return func(c *cacheConfig[K, V]) {
		if n >= 0 {
			c.maxEntries = n
		}
	}
}

// WithDefaultTTL default expiration duration set karta hai jab Set me custom TTL na diya ho (default: 5m; 0 = no expiry).
func WithDefaultTTL[K comparable, V any](d time.Duration) Option[K, V] {
	return func(c *cacheConfig[K, V]) {
		if d >= 0 {
			c.defaultTTL = d
		}
	}
}

// WithSweepInterval sets a background cleanup interval for expired entries across all shards.
func WithSweepInterval[K comparable, V any](d time.Duration) Option[K, V] {
	return func(c *cacheConfig[K, V]) {
		if d > 0 {
			c.sweepInterval = d
		}
	}
}

// WithOnEvict tab call hota hai jab koi entry LRU ya expiry ki वजह se evict hoti hai.
func WithOnEvict[K comparable, V any](fn func(key K, val V)) Option[K, V] {
	return func(c *cacheConfig[K, V]) {
		c.onEvict = fn
	}
}

// entry intrusive doubly-linked list node hai (extra list.Element allocation se bachata hai!).
type entry[K comparable, V any] struct {
	key       K
	val       V
	expiresAt int64 // UnixNano; 0 means no expiration
	prev      *entry[K, V]
	next      *entry[K, V]
}

func (e *entry[K, V]) isExpired(nowNano int64) bool {
	return e.expiresAt > 0 && nowNano >= e.expiresAt
}

type shard[K comparable, V any] struct {
	mu       sync.Mutex
	items    map[K]*entry[K, V]
	head     *entry[K, V] // Most recently used
	tail     *entry[K, V] // Least recently used
	maxItems int
	onEvict  func(K, V)
	evictCnt *atomic.Int64
}

func (s *shard[K, V]) pushFront(e *entry[K, V]) {
	e.prev = nil
	e.next = s.head
	if s.head != nil {
		s.head.prev = e
	}
	s.head = e
	if s.tail == nil {
		s.tail = e
	}
}

func (s *shard[K, V]) moveToFront(e *entry[K, V]) {
	if s.head == e {
		return
	}
	s.unlink(e)
	s.pushFront(e)
}

func (s *shard[K, V]) unlink(e *entry[K, V]) {
	if e.prev != nil {
		e.prev.next = e.next
	} else {
		s.head = e.next
	}
	if e.next != nil {
		e.next.prev = e.prev
	} else {
		s.tail = e.prev
	}
	e.prev = nil
	e.next = nil
}

func (s *shard[K, V]) removeEntry(e *entry[K, V], countEvict bool) (K, V) {
	s.unlink(e)
	delete(s.items, e.key)
	if countEvict {
		s.evictCnt.Add(1)
	}
	return e.key, e.val
}

type loadCall[V any] struct {
	done chan struct{}
	val  V
	err  error
}

// Cache ek high-throughput, 64-shard O(1) LRU + TTL in-memory cache hai with built-in Singleflight.
type Cache[K comparable, V any] struct {
	shards     [numShards]shard[K, V]
	defaultTTL time.Duration

	hits      atomic.Int64
	misses    atomic.Int64
	evictions atomic.Int64

	flightMu sync.Mutex
	flights  map[K]*loadCall[V]

	stopCh    chan struct{}
	closeOnce sync.Once
}

// New ek configured generic Cache banata hai.
func New[K comparable, V any](opts ...Option[K, V]) *Cache[K, V] {
	cfg := cacheConfig[K, V]{
		maxEntries: 10_000,
		defaultTTL: 5 * time.Minute,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	c := &Cache[K, V]{
		defaultTTL: cfg.defaultTTL,
		flights:    make(map[K]*loadCall[V]),
	}

	perShardMax := 0
	if cfg.maxEntries > 0 {
		perShardMax = (cfg.maxEntries + numShards - 1) / numShards
	}

	for i := range c.shards {
		c.shards[i] = shard[K, V]{
			items:    make(map[K]*entry[K, V]),
			maxItems: perShardMax,
			onEvict:  cfg.onEvict,
			evictCnt: &c.evictions,
		}
	}

	if cfg.sweepInterval > 0 {
		c.stopCh = make(chan struct{})
		go c.sweepLoop(cfg.sweepInterval)
	}

	return c
}

// Close stops any active background sweep goroutine started by WithSweepInterval.
func (c *Cache[K, V]) Close() {
	c.closeOnce.Do(func() {
		if c.stopCh != nil {
			close(c.stopCh)
		}
	})
}

func (c *Cache[K, V]) sweepLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.sweepExpired()
		}
	}
}

func (c *Cache[K, V]) sweepExpired() {
	now := time.Now().UnixNano()
	type evictedItem struct {
		k K
		v V
	}
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		var evicted []evictedItem
		for _, e := range s.items {
			if e.isExpired(now) {
				ek, ev := s.removeEntry(e, true)
				if s.onEvict != nil {
					evicted = append(evicted, evictedItem{k: ek, v: ev})
				}
			}
		}
		onEvict := s.onEvict
		s.mu.Unlock()

		if onEvict != nil {
			for _, item := range evicted {
				onEvict(item.k, item.v)
			}
		}
	}
}

// Get O(1) me key lookup karta hai, expired hone par lazy delete karta hai, aur LRU order update karta hai.
func (c *Cache[K, V]) Get(key K) (V, bool) {
	s := c.getShard(key)

	s.mu.Lock()
	e, ok := s.items[key]
	if !ok {
		s.mu.Unlock()
		c.misses.Add(1)
		var zero V
		return zero, false
	}
	if e.expiresAt > 0 && time.Now().UnixNano() >= e.expiresAt {
		ek, ev := s.removeEntry(e, true)
		onEvict := s.onEvict
		s.mu.Unlock()
		if onEvict != nil {
			onEvict(ek, ev) // Lock ke bahar call karein (deadlock-free!)
		}
		c.misses.Add(1)
		var zero V
		return zero, false
	}
	s.moveToFront(e)
	val := e.val
	s.mu.Unlock()

	c.hits.Add(1)
	return val, true
}

// Peek returns the cached value for key without updating its LRU position or hit/miss counters.
func (c *Cache[K, V]) Peek(key K) (V, bool) {
	s := c.getShard(key)

	s.mu.Lock()
	e, ok := s.items[key]
	if !ok {
		s.mu.Unlock()
		var zero V
		return zero, false
	}
	if e.expiresAt > 0 && time.Now().UnixNano() >= e.expiresAt {
		ek, ev := s.removeEntry(e, true)
		onEvict := s.onEvict
		s.mu.Unlock()
		if onEvict != nil {
			onEvict(ek, ev)
		}
		var zero V
		return zero, false
	}
	val := e.val
	s.mu.Unlock()
	return val, true
}

// Has reports whether key exists in the cache and is not expired.
func (c *Cache[K, V]) Has(key K) bool {
	_, ok := c.Peek(key)
	return ok
}

// Set O(1) me key-value store karta hai. Optional custom ttl pass kar sakte hain (0 = no expiry).
func (c *Cache[K, V]) Set(key K, val V, ttl ...time.Duration) {
	d := c.defaultTTL
	if len(ttl) > 0 {
		d = ttl[0]
	}

	var exp int64
	if d > 0 {
		exp = time.Now().Add(d).UnixNano()
	}
	now := time.Now().UnixNano()

	type evictedItem struct {
		k K
		v V
	}
	var evicted []evictedItem

	s := c.getShard(key)
	s.mu.Lock()
	onEvict := s.onEvict

	if existing, ok := s.items[key]; ok {
		existing.val = val
		existing.expiresAt = exp
		s.moveToFront(existing)
		s.mu.Unlock()
		return
	}

	// Bounded O(1) LRU tail sweep: agar tail par expired entries hain toh pehle unhe hatayein
	for i := 0; i < sweepBatchMax && s.tail != nil && s.tail.isExpired(now); i++ {
		ek, ev := s.removeEntry(s.tail, true)
		if onEvict != nil {
			evicted = append(evicted, evictedItem{k: ek, v: ev})
		}
	}

	// Capacity full ho toh least-recently-used tail evict karein (O(1))
	if s.maxItems > 0 && len(s.items) >= s.maxItems && s.tail != nil {
		ek, ev := s.removeEntry(s.tail, true)
		if onEvict != nil {
			evicted = append(evicted, evictedItem{k: ek, v: ev})
		}
	}

	e := &entry[K, V]{
		key:       key,
		val:       val,
		expiresAt: exp,
	}
	s.items[key] = e
	s.pushFront(e)
	s.mu.Unlock()

	for _, item := range evicted {
		onEvict(item.k, item.v)
	}
}

// GetSet atomically updates key to val and returns its previous value and true if present.
func (c *Cache[K, V]) GetSet(key K, val V, ttl ...time.Duration) (V, bool) {
	d := c.defaultTTL
	if len(ttl) > 0 {
		d = ttl[0]
	}

	var exp int64
	if d > 0 {
		exp = time.Now().Add(d).UnixNano()
	}
	now := time.Now().UnixNano()

	s := c.getShard(key)
	s.mu.Lock()
	if existing, ok := s.items[key]; ok && !existing.isExpired(now) {
		oldVal := existing.val
		existing.val = val
		existing.expiresAt = exp
		s.moveToFront(existing)
		s.mu.Unlock()
		c.hits.Add(1)
		return oldVal, true
	}
	s.mu.Unlock()
	c.Set(key, val, ttl...)
	var zero V
	return zero, false
}

// MGet returns a map containing all found non-expired keys and their values.
func (c *Cache[K, V]) MGet(keys ...K) map[K]V {
	out := make(map[K]V, len(keys))
	for _, k := range keys {
		if val, ok := c.Get(k); ok {
			out[k] = val
		}
	}
	return out
}

// MSet inserts multiple key-value pairs into the cache with an optional TTL override.
func (c *Cache[K, V]) MSet(items map[K]V, ttl ...time.Duration) {
	for k, v := range items {
		c.Set(k, v, ttl...)
	}
}

// GetOrLoad cache check karta hai; miss hone par Singleflight se loader(ctx) ko sirf 1 baar chalata hai
// (Cache Stampede protection) aur result ko cache me save kar deta hai.
func (c *Cache[K, V]) GetOrLoad(ctx context.Context, key K, ttl time.Duration, loader func(context.Context) (V, error)) (val V, err error) {
	if cached, ok := c.Get(key); ok {
		return cached, nil
	}
	if loader == nil {
		var zero V
		return zero, fmt.Errorf("cachex: loader cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	c.flightMu.Lock()
	if call, exists := c.flights[key]; exists {
		c.flightMu.Unlock()
		select {
		case <-ctx.Done():
			var zero V
			return zero, ctx.Err()
		case <-call.done:
			return call.val, call.err
		}
	}

	call := &loadCall[V]{done: make(chan struct{})}
	c.flights[key] = call
	c.flightMu.Unlock()

	defer func() {
		if r := recover(); r != nil {
			call.err = fmt.Errorf("cachex: loader panicked: %v", r)
		}
		close(call.done)

		c.flightMu.Lock()
		delete(c.flights, key)
		c.flightMu.Unlock()

		val = call.val
		err = call.err
	}()

	call.val, call.err = loader(ctx)
	if call.err == nil {
		c.Set(key, call.val, ttl)
	}
	return
}

// Delete cache se key remove karta hai aur true return karta hai agar key exist karti thi.
func (c *Cache[K, V]) Delete(key K) bool {
	s := c.getShard(key)
	s.mu.Lock()
	e, ok := s.items[key]
	if !ok {
		s.mu.Unlock()
		return false
	}
	ek, ev := s.removeEntry(e, false)
	onEvict := s.onEvict
	s.mu.Unlock()

	if onEvict != nil {
		onEvict(ek, ev)
	}
	return true
}

// Len total stored entries return karta hai.
func (c *Cache[K, V]) Len() int {
	total := 0
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		total += len(s.items)
		s.mu.Unlock()
	}
	return total
}

// Clear cache ki saari entries remove karta hai.
func (c *Cache[K, V]) Clear() {
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		s.items = make(map[K]*entry[K, V])
		s.head = nil
		s.tail = nil
		s.mu.Unlock()
	}
}

// Stats cache ke Hits, Misses, aur Evictions return karta hai.
func (c *Cache[K, V]) Stats() Stats {
	return Stats{
		Hits:      c.hits.Load(),
		Misses:    c.misses.Load(),
		Evictions: c.evictions.Load(),
	}
}

func (c *Cache[K, V]) getShard(key K) *shard[K, V] {
	var h uint32 = 2166136261
	switch k := any(key).(type) {
	case string:
		for i := 0; i < len(k); i++ {
			h ^= uint32(k[i])
			h *= 16777619
		}
	case int:
		h = uint32(k) ^ uint32(k>>16)
	case int64:
		h = uint32(k) ^ uint32(k>>32)
	case uint64:
		h = uint32(k) ^ uint32(k>>32)
	case int32:
		h = uint32(k)
	case uint32:
		h = k
	case uint:
		h = uint32(k)
	case byte:
		h = uint32(k)
	default:
		s := fmt.Sprint(k)
		for i := 0; i < len(s); i++ {
			h ^= uint32(s[i])
			h *= 16777619
		}
	}
	return &c.shards[h&(numShards-1)]
}
