package limiter

import (
	"context"
	"sync"
	"time"
)

// Decision captures the outcome of a rate limit check.
type Decision struct {
	// Allowed indicates whether the request is permitted.
	Allowed bool
	// Remaining tokens available in the current window/bucket.
	Remaining int64
	// RetryAfter is a hint for clients when to retry if not allowed.
	RetryAfter time.Duration
	// Limit is the configured maximum tokens per period.
	Limit int64
	// ResetAfter indicates when the bucket is expected to be fully refilled.
	ResetAfter time.Duration
}

// Limiter defines the interface for distributed rate limiting.
// Implementations must be safe for concurrent use.
type Limiter interface {
	// Allow attempts to consume one token for the given key and returns a Decision.
	Allow(ctx context.Context, key string) (Decision, error)
	// AllowN attempts to consume n tokens for the given key and returns a Decision.
	AllowN(ctx context.Context, key string, n int64) (Decision, error)
}

// Options configures a token bucket style limiter.
type Options struct {
	// Limit is the maximum number of tokens in the bucket.
	Limit int64
	// RefillRate is tokens added per second (can be fractional via nanos part).
	RefillRate float64
	// Burst allows temporary bursts above steady state, capped at Limit if zero.
	Burst int64
	// Prefix to namespace keys in the backend store.
	Prefix string

	// SkewAware configurations
	// MaxSkewThreshold is the maximum acceptable clock skew in milliseconds.
	// If detected skew exceeds this, the limiter will use more conservative settings.
	MaxSkewThreshold time.Duration
	// SkewDetectionWindow is how often to check for clock skew.
	SkewDetectionWindow time.Duration
	// EnableSkewDetection enables automatic skew detection and correction.
	EnableSkewDetection bool
	// ConservativeMode enables conservative rate limiting when skew is detected.
	ConservativeMode bool
	// SlidingWindow enables sliding window rate limiting instead of token bucket.
	SlidingWindow bool
	// WindowSize is the sliding window size (only used when SlidingWindow=true).
	WindowSize time.Duration
}

// Validate fills defaults and validates the options.
func (o *Options) Validate() {
	if o.Limit <= 0 {
		o.Limit = 100
	}
	if o.RefillRate <= 0 {
		o.RefillRate = float64(o.Limit)
	}
	if o.Burst <= 0 {
		o.Burst = o.Limit
	}

	// Set default skew-aware configurations
	if o.MaxSkewThreshold <= 0 {
		o.MaxSkewThreshold = 100 * time.Millisecond // 100ms default
	}
	if o.SkewDetectionWindow <= 0 {
		o.SkewDetectionWindow = 30 * time.Second // Check every 30 seconds
	}
	if o.WindowSize <= 0 && o.SlidingWindow {
		o.WindowSize = time.Minute // 1 minute default window
	}
}

// SkewInfo contains information about detected clock skew.
type SkewInfo struct {
	// DetectedSkew is the measured clock skew in milliseconds.
	DetectedSkew time.Duration
	// LastChecked is when the skew was last measured.
	LastChecked time.Time
	// RedisTime is the Redis server time at last check.
	RedisTime time.Time
	// ClientTime is the client time at last check.
	ClientTime time.Time
	// IsValid indicates if the skew measurement is valid.
	IsValid bool
}

// SkewDetector handles clock skew detection and correction.
type SkewDetector struct {
	mu            sync.RWMutex
	skewInfo      SkewInfo
	lastCheck     time.Time
	checkInterval time.Duration
	maxSkew       time.Duration
}

// NewSkewDetector creates a new skew detector.
func NewSkewDetector(checkInterval, maxSkew time.Duration) *SkewDetector {
	return &SkewDetector{
		checkInterval: checkInterval,
		maxSkew:       maxSkew,
	}
}

// GetSkewInfo returns the current skew information.
func (sd *SkewDetector) GetSkewInfo() SkewInfo {
	sd.mu.RLock()
	defer sd.mu.RUnlock()
	return sd.skewInfo
}

// UpdateSkew updates the skew measurement.
func (sd *SkewDetector) UpdateSkew(redisTime, clientTime time.Time) {
	sd.mu.Lock()
	defer sd.mu.Unlock()

	skew := clientTime.Sub(redisTime)
	sd.skewInfo = SkewInfo{
		DetectedSkew: skew,
		LastChecked:  time.Now(),
		RedisTime:    redisTime,
		ClientTime:   clientTime,
		IsValid:      true,
	}
	sd.lastCheck = time.Now()
}

// ShouldCheckSkew returns true if it's time to check for skew.
func (sd *SkewDetector) ShouldCheckSkew() bool {
	sd.mu.RLock()
	defer sd.mu.RUnlock()
	return time.Since(sd.lastCheck) >= sd.checkInterval
}

// IsSkewExcessive returns true if the detected skew exceeds the threshold.
func (sd *SkewDetector) IsSkewExcessive() bool {
	sd.mu.RLock()
	defer sd.mu.RUnlock()
	if !sd.skewInfo.IsValid {
		return false
	}
	return sd.skewInfo.DetectedSkew > sd.maxSkew || sd.skewInfo.DetectedSkew < -sd.maxSkew
}

// GetAdjustedTime returns time adjusted for detected skew.
func (sd *SkewDetector) GetAdjustedTime(clientTime time.Time) time.Time {
	sd.mu.RLock()
	defer sd.mu.RUnlock()
	if !sd.skewInfo.IsValid || !sd.IsSkewExcessive() {
		return clientTime
	}
	// Adjust client time by the detected skew
	return clientTime.Add(-sd.skewInfo.DetectedSkew)
}
