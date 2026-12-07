package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestTTLCacheExpirationAndCapacity(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c := NewTTLCache[string, int](5, 10*time.Second)
	c.nowFunc = func() time.Time { return now }

	for i := 0; i < 5; i++ {
		now = now.Add(time.Second)
		c.Store(fmt.Sprintf("k%d", i), i)
	}
	if got := c.Len(); got != 5 {
		t.Fatalf("expected len 5, got %d", got)
	}

	// Переполнение вытесняет самую старую запись k0
	now = now.Add(time.Second)
	c.Store("k5", 5)
	if _, ok := c.Load("k0"); ok {
		t.Fatalf("expected oldest key k0 to be evicted")
	}
	if v, ok := c.Load("k5"); !ok || v != 5 {
		t.Fatalf("expected k5=5, got %v (%v)", v, ok)
	}

	// Истечение TTL
	now = now.Add(15 * time.Second)
	if _, ok := c.Load("k5"); ok {
		t.Fatalf("expected k5 to expire")
	}
	if got := c.Len(); got != 0 {
		t.Fatalf("expected len 0 after expiration, got %d", got)
	}
}

func TestTTLCacheLoadOrStoreAndDelete(t *testing.T) {
	c := NewTTLCache[int64, bool](100, time.Minute)
	if v, loaded := c.LoadOrStore(42, true); loaded || !v {
		t.Fatalf("expected first LoadOrStore to store, got v=%v loaded=%v", v, loaded)
	}
	if v, loaded := c.LoadOrStore(42, false); !loaded || !v {
		t.Fatalf("expected second LoadOrStore to return existing true, got v=%v loaded=%v", v, loaded)
	}
	if v, loaded := c.LoadAndDelete(42); !loaded || !v {
		t.Fatalf("expected LoadAndDelete to return true, got v=%v loaded=%v", v, loaded)
	}
	if _, ok := c.Load(42); ok {
		t.Fatalf("expected key 42 to be deleted")
	}
}

func TestTTLCacheConcurrentAccess(t *testing.T) {
	c := NewTTLCache[int, int](50, 50*time.Millisecond)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				k := (id*100 + i) % 80
				c.Store(k, i)
				_, _ = c.Load(k)
				_, _ = c.LoadOrStore(k+1000, i)
				if i%7 == 0 {
					c.Delete(k)
				}
			}
		}(g)
	}
	wg.Wait()
	if c.Len() > 50 {
		t.Fatalf("cache exceeded maxEntries: %d", c.Len())
	}
}
