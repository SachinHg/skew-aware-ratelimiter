package cache

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/yourname/rl-prod/internal/limiter"
)

func TestIntelligentCache_GetSet(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Test setting and getting
	cache.Set(context.Background(), "test-key", decision, 1*time.Minute)

	retrieved, found := cache.Get(context.Background(), "test-key")
	if !found {
		t.Error("Expected to find cached decision")
	}

	if retrieved.Allowed != decision.Allowed {
		t.Errorf("Expected Allowed=%v, got %v", decision.Allowed, retrieved.Allowed)
	}

	if retrieved.Remaining != decision.Remaining {
		t.Errorf("Expected Remaining=%v, got %v", decision.Remaining, retrieved.Remaining)
	}
}

func TestIntelligentCache_Expiration(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Set with very short TTL
	cache.Set(context.Background(), "test-key", decision, 1*time.Millisecond)

	// Wait for expiration
	time.Sleep(10 * time.Millisecond)

	_, found := cache.Get(context.Background(), "test-key")
	if found {
		t.Error("Expected expired entry to not be found")
	}
}

func TestIntelligentCache_LRU_Eviction(t *testing.T) {
	config := DefaultCacheConfig()
	config.MaxSize = 3
	config.EvictionPolicy = LRU
	cache := NewIntelligentCache(config)
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Fill cache to capacity
	cache.Set(context.Background(), "key1", decision, 1*time.Minute)
	cache.Set(context.Background(), "key2", decision, 1*time.Minute)
	cache.Set(context.Background(), "key3", decision, 1*time.Minute)

	// Access key1 to make it recently used
	cache.Get(context.Background(), "key1")

	// Add a new key, should evict key2 (least recently used)
	cache.Set(context.Background(), "key4", decision, 1*time.Minute)

	// key1 should still be there (recently accessed)
	_, found := cache.Get(context.Background(), "key1")
	if !found {
		t.Error("Expected key1 to still be in cache")
	}

	// key2 should be evicted
	_, found = cache.Get(context.Background(), "key2")
	if found {
		t.Error("Expected key2 to be evicted")
	}

	// key3 should still be there
	_, found = cache.Get(context.Background(), "key3")
	if !found {
		t.Error("Expected key3 to still be in cache")
	}

	// key4 should be there
	_, found = cache.Get(context.Background(), "key4")
	if !found {
		t.Error("Expected key4 to be in cache")
	}
}

func TestIntelligentCache_LFU_Eviction(t *testing.T) {
	config := DefaultCacheConfig()
	config.MaxSize = 3
	config.EvictionPolicy = LFU
	cache := NewIntelligentCache(config)
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Fill cache to capacity
	cache.Set(context.Background(), "key1", decision, 1*time.Minute)
	cache.Set(context.Background(), "key2", decision, 1*time.Minute)
	cache.Set(context.Background(), "key3", decision, 1*time.Minute)

	// Access key1 multiple times to increase its frequency
	cache.Get(context.Background(), "key1")
	cache.Get(context.Background(), "key1")
	cache.Get(context.Background(), "key1")

	// Access key2 once
	cache.Get(context.Background(), "key2")

	// Add a new key, should evict key3 (least frequently used)
	cache.Set(context.Background(), "key4", decision, 1*time.Minute)

	// key1 should still be there (most frequently used)
	_, found := cache.Get(context.Background(), "key1")
	if !found {
		t.Error("Expected key1 to still be in cache")
	}

	// key2 should still be there
	_, found = cache.Get(context.Background(), "key2")
	if !found {
		t.Error("Expected key2 to still be in cache")
	}

	// key3 should be evicted (least frequently used)
	_, found = cache.Get(context.Background(), "key3")
	if found {
		t.Error("Expected key3 to be evicted")
	}

	// key4 should be there
	_, found = cache.Get(context.Background(), "key4")
	if !found {
		t.Error("Expected key4 to be in cache")
	}
}

func TestIntelligentCache_Stats(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Test initial stats
	stats := cache.Stats()
	if stats.Hits != 0 || stats.Misses != 0 {
		t.Errorf("Expected initial hits=0, misses=0, got hits=%d, misses=%d", stats.Hits, stats.Misses)
	}

	// Add an entry
	cache.Set(context.Background(), "test-key", decision, 1*time.Minute)

	// Test hit
	_, found := cache.Get(context.Background(), "test-key")
	if !found {
		t.Error("Expected to find cached entry")
	}

	stats = cache.Stats()
	if stats.Hits != 1 {
		t.Errorf("Expected hits=1, got %d", stats.Hits)
	}

	// Test miss
	_, found = cache.Get(context.Background(), "nonexistent-key")
	if found {
		t.Error("Expected to not find nonexistent entry")
	}

	stats = cache.Stats()
	if stats.Misses != 1 {
		t.Errorf("Expected misses=1, got %d", stats.Misses)
	}

	if stats.HitRate != 0.5 {
		t.Errorf("Expected hit rate=0.5, got %f", stats.HitRate)
	}
}

func TestIntelligentCache_Clear(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Add some entries
	cache.Set(context.Background(), "key1", decision, 1*time.Minute)
	cache.Set(context.Background(), "key2", decision, 1*time.Minute)

	if cache.Size() != 2 {
		t.Errorf("Expected size=2, got %d", cache.Size())
	}

	// Clear cache
	cache.Clear()

	if cache.Size() != 0 {
		t.Errorf("Expected size=0 after clear, got %d", cache.Size())
	}
}

func TestIntelligentCache_Delete(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Add an entry
	cache.Set(context.Background(), "test-key", decision, 1*time.Minute)

	if cache.Size() != 1 {
		t.Errorf("Expected size=1, got %d", cache.Size())
	}

	// Delete the entry
	cache.Delete("test-key")

	if cache.Size() != 0 {
		t.Errorf("Expected size=0 after delete, got %d", cache.Size())
	}

	// Try to get deleted entry
	_, found := cache.Get(context.Background(), "test-key")
	if found {
		t.Error("Expected deleted entry to not be found")
	}
}

func TestIntelligentCache_ConcurrentAccess(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Test concurrent access
	numGoroutines := 100
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(i int) {
			defer func() { done <- true }()

			key := fmt.Sprintf("key-%d", i)
			cache.Set(context.Background(), key, decision, 1*time.Minute)

			// Try to get the entry
			_, found := cache.Get(context.Background(), key)
			if !found {
				t.Errorf("Expected to find key %s", key)
			}
		}(i)
	}

	// Wait for all goroutines to complete
	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	// Verify cache is still functional
	if cache.Size() == 0 {
		t.Error("Expected cache to have some entries after concurrent access")
	}
}

func TestIntelligentCache_Warmup(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	keys := []string{"key1", "key2", "key3", "key4", "key5"}

	cache.WarmupCache(context.Background(), keys, func(key string) limiter.Decision {
		return limiter.Decision{
			Allowed:   true,
			Remaining: 50,
			Limit:     100,
		}
	})

	if cache.Size() != len(keys) {
		t.Errorf("Expected size=%d after warmup, got %d", len(keys), cache.Size())
	}

	// Verify all keys are accessible
	for _, key := range keys {
		_, found := cache.Get(context.Background(), key)
		if !found {
			t.Errorf("Expected to find key %s after warmup", key)
		}
	}
}

func TestIntelligentCache_GetTopKeys(t *testing.T) {
	cache := NewIntelligentCache(DefaultCacheConfig())
	defer cache.Close()

	decision := limiter.Decision{
		Allowed:   true,
		Remaining: 50,
		Limit:     100,
	}

	// Add entries with different access patterns
	cache.Set(context.Background(), "frequent", decision, 1*time.Minute)
	cache.Set(context.Background(), "medium", decision, 1*time.Minute)
	cache.Set(context.Background(), "rare", decision, 1*time.Minute)

	// Access frequent key multiple times
	cache.Get(context.Background(), "frequent")
	cache.Get(context.Background(), "frequent")
	cache.Get(context.Background(), "frequent")

	// Access medium key once
	cache.Get(context.Background(), "medium")

	// Get top keys
	topKeys := cache.GetTopKeys(2)

	if len(topKeys) != 2 {
		t.Errorf("Expected 2 top keys, got %d", len(topKeys))
	}

	// Most frequent should be first
	if topKeys[0] != "frequent" {
		t.Errorf("Expected most frequent key to be first, got %s", topKeys[0])
	}
}

func TestCacheConfig_Default(t *testing.T) {
	config := DefaultCacheConfig()

	if config.MaxSize != 10000 {
		t.Errorf("Expected MaxSize=10000, got %d", config.MaxSize)
	}

	if config.DefaultTTL != 30*time.Second {
		t.Errorf("Expected DefaultTTL=30s, got %v", config.DefaultTTL)
	}

	if config.StalenessThreshold != 10*time.Second {
		t.Errorf("Expected StalenessThreshold=10s, got %v", config.StalenessThreshold)
	}

	if config.CleanupInterval != 5*time.Minute {
		t.Errorf("Expected CleanupInterval=5m, got %v", config.CleanupInterval)
	}

	if config.EvictionPolicy != LRU {
		t.Errorf("Expected EvictionPolicy=LRU, got %v", config.EvictionPolicy)
	}

	if config.RefreshPolicy != Hybrid {
		t.Errorf("Expected RefreshPolicy=Hybrid, got %v", config.RefreshPolicy)
	}
}
