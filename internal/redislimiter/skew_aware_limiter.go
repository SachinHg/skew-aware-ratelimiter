package redislimiter

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/yourname/rl-prod/internal/cache"
	"github.com/yourname/rl-prod/internal/circuitbreaker"
	"github.com/yourname/rl-prod/internal/limiter"
	"github.com/yourname/rl-prod/internal/metrics"
	"github.com/yourname/rl-prod/internal/monitoring"
	"github.com/yourname/rl-prod/internal/validation"
)

// SkewAwareRedisLimiter is a Redis-based rate limiter with clock skew detection and correction.
type SkewAwareRedisLimiter struct {
	client         *redis.Client
	opts           limiter.Options
	keyFn          func(string) string
	skewDetector   *limiter.SkewDetector
	metrics        metrics.MetricsCollector
	validator      *validation.Validator
	circuitBreaker *circuitbreaker.CircuitBreaker
	perfMonitor    *monitoring.PerformanceMonitor
	cache          *cache.IntelligentCache
}

// NewSkewAware creates a new skew-aware Redis rate limiter.
func NewSkewAware(client *redis.Client, opts limiter.Options) *SkewAwareRedisLimiter {
	opts.Validate()
	keyPrefix := opts.Prefix
	if keyPrefix == "" {
		keyPrefix = "rl:skew:"
	}

	skewDetector := limiter.NewSkewDetector(opts.SkewDetectionWindow, opts.MaxSkewThreshold)
	metricsCollector := metrics.NewLockFreeMetrics()
	validator := validation.NewValidator()
	circuitBreaker := circuitbreaker.New(circuitbreaker.DefaultConfig())
	perfMonitor := monitoring.NewPerformanceMonitor(1.0, 1*time.Second)

	// Initialize intelligent cache
	cacheConfig := cache.DefaultCacheConfig()
	cacheConfig.MaxSize = 10000 // Cache up to 10K keys
	cacheConfig.DefaultTTL = 30 * time.Second
	cacheConfig.StalenessThreshold = 10 * time.Second
	cacheConfig.EvictionPolicy = cache.LRU
	cacheConfig.RefreshPolicy = cache.Hybrid
	intelligentCache := cache.NewIntelligentCache(cacheConfig)

	return &SkewAwareRedisLimiter{
		client:         client,
		opts:           opts,
		keyFn:          func(k string) string { return keyPrefix + k },
		skewDetector:   skewDetector,
		metrics:        metricsCollector,
		validator:      validator,
		circuitBreaker: circuitBreaker,
		perfMonitor:    perfMonitor,
		cache:          intelligentCache,
	}
}

// Allow attempts to consume one token for the given key.
func (r *SkewAwareRedisLimiter) Allow(ctx context.Context, key string) (limiter.Decision, error) {
	return r.AllowN(ctx, key, 1)
}

// AllowN attempts to consume n tokens for the given key.
func (r *SkewAwareRedisLimiter) AllowN(ctx context.Context, key string, n int64) (limiter.Decision, error) {
	// Validate inputs
	if err := r.validateInputs(key, n); err != nil {
		return limiter.Decision{}, fmt.Errorf("validation failed: %w", err)
	}

	start := time.Now()

	// Sanitize the key to prevent injection attacks
	sanitizedKey := r.validator.SanitizeKey(key)
	k := r.keyFn(sanitizedKey)

	// Check cache first
	if cachedDecision, found := r.cache.Get(ctx, k); found {
		// Record cache hit metrics
		latency := time.Since(start)
		r.metrics.RecordRequest(*cachedDecision, latency, nil)
		r.perfMonitor.RecordRequestProcessed(latency, 1, !cachedDecision.Allowed)
		return *cachedDecision, nil
	}

	// Check if we need to update skew detection
	if r.opts.EnableSkewDetection && r.skewDetector.ShouldCheckSkew() {
		r.updateSkewDetection(ctx)
	}

	// Get current time and adjust for skew if needed
	clientTime := time.Now()
	if r.opts.EnableSkewDetection && r.skewDetector.IsSkewExcessive() {
		clientTime = r.skewDetector.GetAdjustedTime(clientTime)
	}

	now := clientTime.UnixMicro()

	// Use circuit breaker to protect Redis operations
	var decision limiter.Decision
	var err error

	circuitErr := r.circuitBreaker.ExecuteWithContext(ctx, func() error {
		var innerErr error
		if r.opts.SlidingWindow {
			decision, innerErr = r.allowNWithSlidingWindow(ctx, k, now, n)
		} else {
			decision, innerErr = r.allowNWithTokenBucket(ctx, k, now, n)
		}
		return innerErr
	})

	if circuitErr != nil {
		// Circuit breaker is open or there was an error
		if circuitbreaker.IsCircuitOpenError(circuitErr) {
			// Circuit is open, return a conservative decision
			decision = limiter.Decision{
				Allowed:    false,
				Remaining:  0,
				RetryAfter: r.opts.SkewDetectionWindow,
				Limit:      r.opts.Limit,
				ResetAfter: r.opts.SkewDetectionWindow,
			}
			err = fmt.Errorf("circuit breaker open: %w", circuitErr)
		} else {
			// Other error from Redis operation
			err = circuitErr
		}
	}

	// Record metrics and performance data
	latency := time.Since(start)
	r.metrics.RecordRequest(decision, latency, err)

	// Record performance metrics
	r.perfMonitor.RecordRequestProcessed(latency, 1, !decision.Allowed)
	if err != nil {
		r.perfMonitor.RecordRedisOperation(latency, err)
	}

	// Cache the result if successful
	if err == nil {
		// Determine cache TTL based on decision
		cacheTTL := r.calculateCacheTTL(decision)
		r.cache.Set(ctx, k, decision, cacheTTL)
	}

	return decision, err
}

// updateSkewDetection performs clock skew detection by comparing client and Redis times.
func (r *SkewAwareRedisLimiter) updateSkewDetection(ctx context.Context) {
	clientTime := time.Now()

	// Get Redis time using TIME command
	redisTimeResult, err := r.client.Time(ctx).Result()
	if err != nil {
		// If we can't get Redis time, skip skew detection
		return
	}

	redisTime := time.Unix(redisTimeResult.Unix(), 0)
	r.skewDetector.UpdateSkew(redisTime, clientTime)

	// Record skew detection metrics
	skewInfo := r.skewDetector.GetSkewInfo()
	r.metrics.RecordSkewCheck(skewInfo)
}

// allowNWithTokenBucket implements token bucket rate limiting.
func (r *SkewAwareRedisLimiter) allowNWithTokenBucket(ctx context.Context, key string, now int64, n int64) (limiter.Decision, error) {
	// Use conservative settings if skew is excessive
	limit := r.opts.Limit
	burst := r.opts.Burst
	rate := r.opts.RefillRate

	if r.opts.EnableSkewDetection && r.opts.ConservativeMode && r.skewDetector.IsSkewExcessive() {
		// Reduce limits by 20% when skew is detected
		limit = int64(float64(limit) * 0.8)
		burst = int64(float64(burst) * 0.8)
		rate = rate * 0.8
	}

	script := getTokenBucketScript()
	res, err := script.Run(ctx, r.client, []string{key},
		limit, burst, rate, now, n).Result()
	if err != nil {
		return limiter.Decision{}, fmt.Errorf("redis eval: %w", err)
	}

	return r.parseDecisionResult(res, limit)
}

// allowNWithSlidingWindow implements sliding window rate limiting.
func (r *SkewAwareRedisLimiter) allowNWithSlidingWindow(ctx context.Context, key string, now int64, n int64) (limiter.Decision, error) {
	limit := r.opts.Limit
	windowSizeMs := r.opts.WindowSize.Milliseconds()

	if r.opts.EnableSkewDetection && r.opts.ConservativeMode && r.skewDetector.IsSkewExcessive() {
		// Reduce limits by 20% when skew is detected
		limit = int64(float64(limit) * 0.8)
	}

	script := getSlidingWindowScript()
	res, err := script.Run(ctx, r.client, []string{key},
		limit, windowSizeMs, now, n).Result()
	if err != nil {
		return limiter.Decision{}, fmt.Errorf("redis eval: %w", err)
	}

	return r.parseDecisionResult(res, limit)
}

// parseDecisionResult parses the Redis script result into a Decision.
func (r *SkewAwareRedisLimiter) parseDecisionResult(res interface{}, limit int64) (limiter.Decision, error) {
	arr, ok := res.([]interface{})
	if !ok || len(arr) < 4 {
		return limiter.Decision{}, fmt.Errorf("unexpected script result: %T %v", res, res)
	}

	allowed := arr[0].(int64) == 1
	remaining := toInt64(arr[1])
	retryAfterMs := toInt64(arr[2])
	resetAfterMs := toInt64(arr[3])

	return limiter.Decision{
		Allowed:    allowed,
		Remaining:  remaining,
		RetryAfter: time.Duration(retryAfterMs) * time.Millisecond,
		Limit:      limit,
		ResetAfter: time.Duration(resetAfterMs) * time.Millisecond,
	}, nil
}

// toInt64 safely converts interface{} to int64.
func toInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(val)
	default:
		return 0
	}
}

// GetSkewInfo returns the current skew detection information.
func (r *SkewAwareRedisLimiter) GetSkewInfo() limiter.SkewInfo {
	return r.skewDetector.GetSkewInfo()
}

// ForceSkewCheck forces an immediate skew detection check.
func (r *SkewAwareRedisLimiter) ForceSkewCheck(ctx context.Context) error {
	r.updateSkewDetection(ctx)
	return nil
}

// GetMetrics returns the current metrics snapshot.
func (r *SkewAwareRedisLimiter) GetMetrics() metrics.MetricsSnapshot {
	return r.metrics.GetSnapshot()
}

// ResetMetrics resets all metrics to zero.
func (r *SkewAwareRedisLimiter) ResetMetrics() {
	r.metrics.Reset()
}

// GetCircuitBreakerStats returns circuit breaker statistics.
func (r *SkewAwareRedisLimiter) GetCircuitBreakerStats() circuitbreaker.Stats {
	return r.circuitBreaker.Stats()
}

// GetPerformanceMetrics returns comprehensive performance metrics.
func (r *SkewAwareRedisLimiter) GetPerformanceMetrics() monitoring.PerformanceSnapshot {
	return r.perfMonitor.GetSnapshot()
}

// GetCacheStats returns cache statistics.
func (r *SkewAwareRedisLimiter) GetCacheStats() cache.CacheStats {
	return r.cache.Stats()
}

// ClearCache clears the intelligent cache.
func (r *SkewAwareRedisLimiter) ClearCache() {
	r.cache.Clear()
}

// WarmupCache preloads the cache with frequently accessed keys.
func (r *SkewAwareRedisLimiter) WarmupCache(ctx context.Context, keys []string) {
	r.cache.WarmupCache(ctx, keys, func(key string) limiter.Decision {
		// This would typically fetch from Redis, but for warmup we'll use a default decision
		return limiter.Decision{
			Allowed:    true,
			Remaining:  r.opts.Limit - 1,
			Limit:      r.opts.Limit,
			ResetAfter: time.Minute,
		}
	})
}

// calculateCacheTTL determines the appropriate cache TTL based on the decision.
func (r *SkewAwareRedisLimiter) calculateCacheTTL(decision limiter.Decision) time.Duration {
	// Base TTL
	baseTTL := 30 * time.Second

	// Adjust TTL based on decision
	if !decision.Allowed {
		// If denied, cache for a shorter time to allow quick retry
		return time.Minute
	}

	// If allowed, cache based on remaining tokens
	if decision.Remaining <= 0 {
		// No tokens remaining, cache for reset time
		return decision.ResetAfter
	}

	// If plenty of tokens remaining, cache for longer
	if decision.Remaining > r.opts.Limit/2 {
		return baseTTL * 2 // Cache for 1 minute
	}

	return baseTTL
}

// AllowNBatch processes multiple rate limiting requests in a single Redis operation.
func (r *SkewAwareRedisLimiter) AllowNBatch(ctx context.Context, keys []string, n int64) ([]limiter.Decision, error) {
	if len(keys) == 0 {
		return nil, nil
	}

	// Validate inputs
	for _, key := range keys {
		if err := r.validateInputs(key, n); err != nil {
			return nil, fmt.Errorf("validation failed for key %s: %w", key, err)
		}
	}

	start := time.Now()

	// Sanitize keys
	sanitizedKeys := make([]string, len(keys))
	for i, key := range keys {
		sanitizedKeys[i] = r.keyFn(r.validator.SanitizeKey(key))
	}

	now := time.Now().UnixMicro()

	// Use circuit breaker for batch operations
	var results interface{}
	var err error

	circuitErr := r.circuitBreaker.ExecuteWithContext(ctx, func() error {
		var innerErr error
		script := getBatchOperationsScript()
		results, innerErr = script.Run(ctx, r.client, sanitizedKeys,
			r.opts.Limit, r.opts.Burst, r.opts.RefillRate, now, n).Result()
		return innerErr
	})

	if circuitErr != nil {
		if circuitbreaker.IsCircuitOpenError(circuitErr) {
			// Return conservative decisions for all keys
			decisions := make([]limiter.Decision, len(keys))
			for i := range decisions {
				decisions[i] = limiter.Decision{
					Allowed:    false,
					Remaining:  0,
					RetryAfter: r.opts.SkewDetectionWindow,
					Limit:      r.opts.Limit,
					ResetAfter: r.opts.SkewDetectionWindow,
				}
			}
			return decisions, fmt.Errorf("circuit breaker open: %w", circuitErr)
		}
		return nil, circuitErr
	}

	// Parse results
	decisions := make([]limiter.Decision, len(keys))
	if resultSlice, ok := results.([]interface{}); ok {
		for i, result := range resultSlice {
			if resultArray, ok := result.([]interface{}); ok && len(resultArray) >= 3 {
				allowed, _ := resultArray[0].(int64)
				remaining, _ := resultArray[1].(int64)
				retryAfter, _ := resultArray[2].(int64)

				decisions[i] = limiter.Decision{
					Allowed:    allowed == 1,
					Remaining:  remaining,
					RetryAfter: time.Duration(retryAfter) * time.Millisecond,
					Limit:      r.opts.Limit,
					ResetAfter: time.Duration(retryAfter) * time.Millisecond,
				}
			}
		}
	}

	// Record metrics for batch operation
	latency := time.Since(start)
	for _, decision := range decisions {
		r.metrics.RecordRequest(decision, latency, err)
	}

	return decisions, err
}

// validateInputs validates the inputs for rate limiting.
func (r *SkewAwareRedisLimiter) validateInputs(key string, n int64) error {
	// Validate key
	if err := r.validator.ValidateKey(key); err != nil {
		return err
	}

	// Validate token count
	if err := r.validator.ValidateTokenCount(n); err != nil {
		return err
	}

	// Additional validation against rate limit configuration
	if n > r.opts.Limit {
		return fmt.Errorf("token count (%d) exceeds configured limit (%d)", n, r.opts.Limit)
	}

	return nil
}

var _ limiter.Limiter = (*SkewAwareRedisLimiter)(nil)
