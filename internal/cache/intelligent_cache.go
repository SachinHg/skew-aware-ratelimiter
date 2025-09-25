package cache

import (
	"context"
	"sync"
	"time"

	"github.com/yourname/rl-prod/internal/limiter"
)

// CacheEntry represents a cached rate limit decision.
type CacheEntry struct {
	Decision    limiter.Decision
	ExpiresAt   time.Time
	Key         string
	LastAccess  time.Time
	AccessCount int64
}

// IsExpired checks if the cache entry has expired.
func (e *CacheEntry) IsExpired() bool {
	return time.Now().After(e.ExpiresAt)
}

// IsStale checks if the cache entry is stale and should be refreshed.
func (e *CacheEntry) IsStale(stalenessThreshold time.Duration) bool {
	return time.Since(e.LastAccess) > stalenessThreshold
}

// IntelligentCache provides intelligent caching for rate limiting decisions.
type IntelligentCache struct {
	mu sync.RWMutex

	// Cache storage
	entries map[string]*CacheEntry

	// Configuration
	maxSize            int
	defaultTTL         time.Duration
	stalenessThreshold time.Duration
	cleanupInterval    time.Duration

	// Statistics
	hits      int64
	misses    int64
	evictions int64
	cleanups  int64

	// Background cleanup
	stopChan      chan struct{}
	cleanupTicker *time.Ticker

	// Cache policies
	evictionPolicy EvictionPolicy
	refreshPolicy  RefreshPolicy
}

// EvictionPolicy defines how entries are evicted from cache.
type EvictionPolicy int

const (
	LRU EvictionPolicy = iota // Least Recently Used
	LFU                       // Least Frequently Used
	TTL                       // Time To Live
)

// RefreshPolicy defines how entries are refreshed.
type RefreshPolicy int

const (
	Passive RefreshPolicy = iota // Refresh on access
	Active                       // Proactive refresh
	Hybrid                       // Both passive and active
)

// CacheConfig holds configuration for the intelligent cache.
type CacheConfig struct {
	MaxSize            int            `json:"max_size"`
	DefaultTTL         time.Duration  `json:"default_ttl"`
	StalenessThreshold time.Duration  `json:"staleness_threshold"`
	CleanupInterval    time.Duration  `json:"cleanup_interval"`
	EvictionPolicy     EvictionPolicy `json:"eviction_policy"`
	RefreshPolicy      RefreshPolicy  `json:"refresh_policy"`
}

// DefaultCacheConfig returns a default cache configuration.
func DefaultCacheConfig() CacheConfig {
	return CacheConfig{
		MaxSize:            10000,
		DefaultTTL:         30 * time.Second,
		StalenessThreshold: 10 * time.Second,
		CleanupInterval:    5 * time.Minute,
		EvictionPolicy:     LRU,
		RefreshPolicy:      Hybrid,
	}
}

// NewIntelligentCache creates a new intelligent cache.
func NewIntelligentCache(config CacheConfig) *IntelligentCache {
	cache := &IntelligentCache{
		entries:            make(map[string]*CacheEntry),
		maxSize:            config.MaxSize,
		defaultTTL:         config.DefaultTTL,
		stalenessThreshold: config.StalenessThreshold,
		cleanupInterval:    config.CleanupInterval,
		evictionPolicy:     config.EvictionPolicy,
		refreshPolicy:      config.RefreshPolicy,
		stopChan:           make(chan struct{}),
	}

	// Start background cleanup
	cache.cleanupTicker = time.NewTicker(cache.cleanupInterval)
	go cache.backgroundCleanup()

	return cache
}

// Get retrieves a cached rate limiting decision.
func (c *IntelligentCache) Get(ctx context.Context, key string) (*limiter.Decision, bool) {
	c.mu.RLock()
	entry, exists := c.entries[key]
	c.mu.RUnlock()

	if !exists {
		c.misses++
		return nil, false
	}

	// Check if expired
	if entry.IsExpired() {
		c.mu.Lock()
		delete(c.entries, key)
		c.mu.Unlock()
		c.misses++
		return nil, false
	}

	// Update access statistics
	c.mu.Lock()
	entry.LastAccess = time.Now()
	entry.AccessCount++
	c.mu.Unlock()

	c.hits++

	// Check if stale and needs refresh
	if entry.IsStale(c.stalenessThreshold) && c.refreshPolicy != Passive {
		go c.refreshEntry(ctx, key, entry)
	}

	return &entry.Decision, true
}

// Set stores a rate limiting decision in the cache.
func (c *IntelligentCache) Set(ctx context.Context, key string, decision limiter.Decision, ttl time.Duration) {
	if ttl <= 0 {
		ttl = c.defaultTTL
	}

	entry := &CacheEntry{
		Decision:    decision,
		ExpiresAt:   time.Now().Add(ttl),
		Key:         key,
		LastAccess:  time.Now(),
		AccessCount: 1,
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Check if we need to evict entries
	if len(c.entries) >= c.maxSize && c.entries[key] == nil {
		c.evictEntries(1)
	}

	c.entries[key] = entry
}

// Delete removes an entry from the cache.
func (c *IntelligentCache) Delete(key string) {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

// Clear removes all entries from the cache.
func (c *IntelligentCache) Clear() {
	c.mu.Lock()
	c.entries = make(map[string]*CacheEntry)
	c.mu.Unlock()
}

// Size returns the current number of entries in the cache.
func (c *IntelligentCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

// Stats returns cache statistics.
func (c *IntelligentCache) Stats() CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	totalRequests := c.hits + c.misses
	hitRate := 0.0
	if totalRequests > 0 {
		hitRate = float64(c.hits) / float64(totalRequests)
	}

	return CacheStats{
		Size:        len(c.entries),
		MaxSize:     c.maxSize,
		Hits:        c.hits,
		Misses:      c.misses,
		HitRate:     hitRate,
		Evictions:   c.evictions,
		Cleanups:    c.cleanups,
		Utilization: float64(len(c.entries)) / float64(c.maxSize),
	}
}

// evictEntries removes entries based on the eviction policy.
func (c *IntelligentCache) evictEntries(count int) {
	switch c.evictionPolicy {
	case LRU:
		c.evictLRU(count)
	case LFU:
		c.evictLFU(count)
	case TTL:
		c.evictTTL(count)
	}
}

// evictLRU removes the least recently used entries.
func (c *IntelligentCache) evictLRU(count int) {
	entries := make([]*CacheEntry, 0, len(c.entries))
	for _, entry := range c.entries {
		entries = append(entries, entry)
	}

	// Sort by last access time (oldest first)
	for i := 0; i < len(entries)-1; i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[i].LastAccess.After(entries[j].LastAccess) {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}

	// Remove the oldest entries
	for i := 0; i < count && i < len(entries); i++ {
		delete(c.entries, entries[i].Key)
		c.evictions++
	}
}

// evictLFU removes the least frequently used entries.
func (c *IntelligentCache) evictLFU(count int) {
	entries := make([]*CacheEntry, 0, len(c.entries))
	for _, entry := range c.entries {
		entries = append(entries, entry)
	}

	// Sort by access count (least frequent first)
	for i := 0; i < len(entries)-1; i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[i].AccessCount > entries[j].AccessCount {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}

	// Remove the least frequent entries
	for i := 0; i < count && i < len(entries); i++ {
		delete(c.entries, entries[i].Key)
		c.evictions++
	}
}

// evictTTL removes entries closest to expiration.
func (c *IntelligentCache) evictTTL(count int) {
	entries := make([]*CacheEntry, 0, len(c.entries))
	for _, entry := range c.entries {
		entries = append(entries, entry)
	}

	// Sort by expiration time (closest to expiration first)
	for i := 0; i < len(entries)-1; i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[i].ExpiresAt.After(entries[j].ExpiresAt) {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}

	// Remove entries closest to expiration
	for i := 0; i < count && i < len(entries); i++ {
		delete(c.entries, entries[i].Key)
		c.evictions++
	}
}

// refreshEntry refreshes a stale cache entry.
func (c *IntelligentCache) refreshEntry(ctx context.Context, key string, entry *CacheEntry) {
	// This would typically call back to the rate limiter to refresh the decision
	// For now, we'll just mark it as not stale by updating the last access time
	c.mu.Lock()
	if e, exists := c.entries[key]; exists {
		e.LastAccess = time.Now()
	}
	c.mu.Unlock()
}

// backgroundCleanup performs periodic cleanup of expired entries.
func (c *IntelligentCache) backgroundCleanup() {
	for {
		select {
		case <-c.cleanupTicker.C:
			c.cleanupExpired()
		case <-c.stopChan:
			return
		}
	}
}

// cleanupExpired removes expired entries from the cache.
func (c *IntelligentCache) cleanupExpired() {
	c.mu.Lock()
	defer c.mu.Unlock()

	expiredKeys := make([]string, 0)

	for key, entry := range c.entries {
		if entry.IsExpired() {
			expiredKeys = append(expiredKeys, key)
		}
	}

	for _, key := range expiredKeys {
		delete(c.entries, key)
		c.cleanups++
	}
}

// Close stops the background cleanup and closes the cache.
func (c *IntelligentCache) Close() {
	c.cleanupTicker.Stop()
	close(c.stopChan)
}

// CacheStats holds cache statistics.
type CacheStats struct {
	Size        int     `json:"size"`
	MaxSize     int     `json:"max_size"`
	Hits        int64   `json:"hits"`
	Misses      int64   `json:"misses"`
	HitRate     float64 `json:"hit_rate"`
	Evictions   int64   `json:"evictions"`
	Cleanups    int64   `json:"cleanups"`
	Utilization float64 `json:"utilization"`
}

// WarmupCache preloads the cache with frequently accessed keys.
func (c *IntelligentCache) WarmupCache(ctx context.Context, keys []string, fetcher func(string) limiter.Decision) {
	for _, key := range keys {
		if c.Size() >= c.maxSize {
			break
		}

		decision := fetcher(key)
		c.Set(ctx, key, decision, c.defaultTTL)
	}
}

// GetTopKeys returns the most frequently accessed keys.
func (c *IntelligentCache) GetTopKeys(limit int) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entries := make([]*CacheEntry, 0, len(c.entries))
	for _, entry := range c.entries {
		entries = append(entries, entry)
	}

	// Sort by access count (most frequent first)
	for i := 0; i < len(entries)-1; i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[i].AccessCount < entries[j].AccessCount {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}

	result := make([]string, 0, limit)
	for i := 0; i < limit && i < len(entries); i++ {
		result = append(result, entries[i].Key)
	}

	return result
}
