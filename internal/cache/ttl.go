package cache

import (
	"sync"
	"time"
)

type ttlEntry[V any] struct {
	value     V
	expiresAt time.Time
	touchedAt time.Time
}

// TTLCache is a thread-safe bounded cache with per-entry TTL expiration.
type TTLCache[K comparable, V any] struct {
	mu         sync.RWMutex
	entries    map[K]ttlEntry[V]
	maxEntries int
	ttl        time.Duration
	nowFunc    func() time.Time
}

// NewTTLCache creates a bounded TTL cache.
// Setting maxEntries <= 0 disables size eviction; setting ttl <= 0 disables time expiration.
func NewTTLCache[K comparable, V any](maxEntries int, ttl time.Duration) *TTLCache[K, V] {
	return &TTLCache[K, V]{
		entries:    make(map[K]ttlEntry[V]),
		maxEntries: maxEntries,
		ttl:        ttl,
		nowFunc:    time.Now,
	}
}

func (c *TTLCache[K, V]) now() time.Time {
	if c.nowFunc != nil {
		return c.nowFunc()
	}
	return time.Now()
}

func (c *TTLCache[K, V]) isExpired(e ttlEntry[V], now time.Time) bool {
	return c.ttl > 0 && !e.expiresAt.IsZero() && now.After(e.expiresAt)
}

func (c *TTLCache[K, V]) ensureCapacityLocked(now time.Time) {
	if c.maxEntries <= 0 || len(c.entries) < c.maxEntries {
		return
	}
	// Remove expired entries first.
	for k, e := range c.entries {
		if c.isExpired(e, now) {
			delete(c.entries, k)
		}
	}
	if len(c.entries) < c.maxEntries {
		return
	}
	// Evict the oldest ~10% (at least 1) if capacity is still exceeded.
	toEvict := c.maxEntries / 10
	if toEvict < 1 {
		toEvict = 1
	}
	for i := 0; i < toEvict && len(c.entries) > 0; i++ {
		var oldestKey K
		var oldestTime time.Time
		first := true
		for k, e := range c.entries {
			if first || e.touchedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = e.touchedAt
				first = false
			}
		}
		if !first {
			delete(c.entries, oldestKey)
		}
	}
}

// Store inserts or updates an entry in the cache.
func (c *TTLCache[K, V]) Store(key K, value V) {
	now := c.now()
	var exp time.Time
	if c.ttl > 0 {
		exp = now.Add(c.ttl)
	}
	c.mu.Lock()
	if _, exists := c.entries[key]; !exists {
		c.ensureCapacityLocked(now)
	}
	c.entries[key] = ttlEntry[V]{
		value:     value,
		expiresAt: exp,
		touchedAt: now,
	}
	c.mu.Unlock()
}

// Load returns the value for key if present and unexpired.
func (c *TTLCache[K, V]) Load(key K) (V, bool) {
	now := c.now()
	c.mu.RLock()
	e, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		var zero V
		return zero, false
	}
	if c.isExpired(e, now) {
		c.mu.Lock()
		if cur, still := c.entries[key]; still && c.isExpired(cur, now) {
			delete(c.entries, key)
		}
		c.mu.Unlock()
		var zero V
		return zero, false
	}
	return e.value, true
}

// LoadOrStore returns the existing unexpired value or stores and returns value.
func (c *TTLCache[K, V]) LoadOrStore(key K, value V) (V, bool) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		if !c.isExpired(e, now) {
			return e.value, true
		}
		delete(c.entries, key)
	}
	c.ensureCapacityLocked(now)
	var exp time.Time
	if c.ttl > 0 {
		exp = now.Add(c.ttl)
	}
	c.entries[key] = ttlEntry[V]{
		value:     value,
		expiresAt: exp,
		touchedAt: now,
	}
	return value, false
}

// LoadAndDelete removes key and returns its value if present and unexpired.
func (c *TTLCache[K, V]) LoadAndDelete(key K) (V, bool) {
	now := c.now()
	c.mu.Lock()
	e, ok := c.entries[key]
	if ok {
		delete(c.entries, key)
	}
	c.mu.Unlock()
	if !ok || c.isExpired(e, now) {
		var zero V
		return zero, false
	}
	return e.value, true
}

// Delete removes key from the cache.
func (c *TTLCache[K, V]) Delete(key K) {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

// Clear removes all entries from the cache.
func (c *TTLCache[K, V]) Clear() {
	c.mu.Lock()
	c.entries = make(map[K]ttlEntry[V])
	c.mu.Unlock()
}

// Len prunes expired entries and returns the count of active entries.
func (c *TTLCache[K, V]) Len() int {
	now := c.now()
	c.mu.Lock()
	for k, e := range c.entries {
		if c.isExpired(e, now) {
			delete(c.entries, k)
		}
	}
	n := len(c.entries)
	c.mu.Unlock()
	return n
}

// Range iterates over a snapshot of all unexpired entries.
func (c *TTLCache[K, V]) Range(fn func(key K, value V) bool) {
	now := c.now()
	type kv struct {
		k K
		v V
	}
	c.mu.RLock()
	snapshot := make([]kv, 0, len(c.entries))
	for k, e := range c.entries {
		if !c.isExpired(e, now) {
			snapshot = append(snapshot, kv{k: k, v: e.value})
		}
	}
	c.mu.RUnlock()
	for _, item := range snapshot {
		if !fn(item.k, item.v) {
			return
		}
	}
}
