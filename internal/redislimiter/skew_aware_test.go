package redislimiter

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/yourname/rl-prod/internal/limiter"
)

func TestSkewAwareRedisLimiter_BasicFunctionality(t *testing.T) {
	// Skip if Redis is not available
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               10,
		RefillRate:          5.0,
		Burst:               15,
		Prefix:              "test:skew:",
		EnableSkewDetection: true,
		MaxSkewThreshold:    100 * time.Millisecond,
		SkewDetectionWindow: 1 * time.Second,
		ConservativeMode:    true,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	// Test basic rate limiting
	decision, err := rl.Allow(ctx, "test-key")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !decision.Allowed {
		t.Error("Expected request to be allowed")
	}
	if decision.Remaining != 9 {
		t.Errorf("Expected 9 remaining, got %d", decision.Remaining)
	}

	// Test consuming multiple tokens
	decision, err = rl.AllowN(ctx, "test-key", 3)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !decision.Allowed {
		t.Error("Expected request to be allowed")
	}
	if decision.Remaining != 6 {
		t.Errorf("Expected 6 remaining, got %d", decision.Remaining)
	}
}

func TestSkewAwareRedisLimiter_SkewDetection(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               10,
		RefillRate:          5.0,
		Burst:               15,
		Prefix:              "test:skew:",
		EnableSkewDetection: true,
		MaxSkewThreshold:    50 * time.Millisecond,
		SkewDetectionWindow: 100 * time.Millisecond, // Check frequently
		ConservativeMode:    true,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	// Force a skew check
	err := rl.ForceSkewCheck(ctx)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Get skew info
	skewInfo := rl.GetSkewInfo()
	if !skewInfo.IsValid {
		t.Error("Expected skew info to be valid")
	}

	// The skew should be relatively small in a test environment
	if skewInfo.DetectedSkew > time.Second {
		t.Errorf("Expected skew to be less than 1 second, got %v", skewInfo.DetectedSkew)
	}
}

func TestSkewAwareRedisLimiter_SlidingWindow(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               5,
		RefillRate:          10.0,
		Burst:               10,
		Prefix:              "test:sliding:",
		EnableSkewDetection: true,
		SlidingWindow:       true,
		WindowSize:          1 * time.Second,
		MaxSkewThreshold:    100 * time.Millisecond,
		SkewDetectionWindow: 1 * time.Second,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	// Test sliding window rate limiting
	decision, err := rl.Allow(ctx, "sliding-key")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !decision.Allowed {
		t.Error("Expected request to be allowed")
	}
	if decision.Remaining != 4 {
		t.Errorf("Expected 4 remaining, got %d", decision.Remaining)
	}

	// Consume all remaining tokens
	for i := 0; i < 4; i++ {
		decision, err = rl.Allow(ctx, "sliding-key")
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
		if !decision.Allowed {
			t.Error("Expected request to be allowed")
		}
	}

	// Should be rate limited now
	decision, err = rl.Allow(ctx, "sliding-key")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if decision.Allowed {
		t.Error("Expected request to be rate limited")
	}
	if decision.Remaining != 0 {
		t.Errorf("Expected 0 remaining, got %d", decision.Remaining)
	}
}

func TestSkewAwareRedisLimiter_Metrics(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               10,
		RefillRate:          5.0,
		Burst:               15,
		Prefix:              "test:metrics:",
		EnableSkewDetection: true,
		MaxSkewThreshold:    100 * time.Millisecond,
		SkewDetectionWindow: 1 * time.Second,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	// Make some requests
	for i := 0; i < 5; i++ {
		_, err := rl.Allow(ctx, "metrics-key")
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Check metrics
	metrics := rl.GetMetrics()
	if metrics.TotalRequests != 5 {
		t.Errorf("Expected 5 total requests, got %d", metrics.TotalRequests)
	}
	if metrics.AllowedRequests != 5 {
		t.Errorf("Expected 5 allowed requests, got %d", metrics.AllowedRequests)
	}
	if metrics.DeniedRequests != 0 {
		t.Errorf("Expected 0 denied requests, got %d", metrics.DeniedRequests)
	}
	if metrics.DenyRate != 0.0 {
		t.Errorf("Expected 0.0 deny rate, got %f", metrics.DenyRate)
	}
}

func TestSkewAwareRedisLimiter_ConservativeMode(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               10,
		RefillRate:          5.0,
		Burst:               15,
		Prefix:              "test:conservative:",
		EnableSkewDetection: true,
		MaxSkewThreshold:    1 * time.Millisecond, // Very low threshold to trigger conservative mode
		SkewDetectionWindow: 100 * time.Millisecond,
		ConservativeMode:    true,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	// Force skew detection
	err := rl.ForceSkewCheck(ctx)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Make a request - should work but with conservative settings
	decision, err := rl.Allow(ctx, "conservative-key")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !decision.Allowed {
		t.Error("Expected request to be allowed")
	}
}

func TestSkewAwareRedisLimiter_ConcurrentAccess(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               100,
		RefillRate:          50.0,
		Burst:               150,
		Prefix:              "test:concurrent:",
		EnableSkewDetection: true,
		MaxSkewThreshold:    100 * time.Millisecond,
		SkewDetectionWindow: 1 * time.Second,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	// Test concurrent access
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				_, err := rl.Allow(ctx, "concurrent-key")
				if err != nil {
					t.Errorf("Expected no error, got %v", err)
				}
			}
			done <- true
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}

	// Check final metrics
	metrics := rl.GetMetrics()
	if metrics.TotalRequests != 100 {
		t.Errorf("Expected 100 total requests, got %d", metrics.TotalRequests)
	}
	if metrics.AllowedRequests <= 0 {
		t.Error("Expected some requests to be allowed")
	}
}

func BenchmarkSkewAwareRedisLimiter_Allow(b *testing.B) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		b.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               1000,
		RefillRate:          500.0,
		Burst:               1500,
		Prefix:              "bench:skew:",
		EnableSkewDetection: true,
		MaxSkewThreshold:    100 * time.Millisecond,
		SkewDetectionWindow: 10 * time.Second,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, err := rl.Allow(ctx, "bench-key")
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkSkewAwareRedisLimiter_SlidingWindow(b *testing.B) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()

	if err := client.Ping(ctx).Err(); err != nil {
		b.Skip("Redis not available")
	}

	opts := limiter.Options{
		Limit:               1000,
		RefillRate:          500.0,
		Burst:               1500,
		Prefix:              "bench:sliding:",
		EnableSkewDetection: true,
		SlidingWindow:       true,
		WindowSize:          60 * time.Second,
		MaxSkewThreshold:    100 * time.Millisecond,
		SkewDetectionWindow: 10 * time.Second,
	}

	rl := NewSkewAware(client, opts)
	defer client.FlushDB(ctx)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, err := rl.Allow(ctx, "bench-sliding-key")
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
