package metrics

import (
	"sync/atomic"
	"time"

	"github.com/yourname/rl-prod/internal/limiter"
)

// LockFreeMetrics provides lock-free metrics collection for high-performance scenarios.
type LockFreeMetrics struct {
	// Atomic counters for basic metrics
	totalRequests   int64
	allowedRequests int64
	deniedRequests  int64
	totalTokens     int64
	consumedTokens  int64

	// Skew detection metrics
	skewChecks         int64
	skewDetections     int64
	excessiveSkewCount int64

	// Error metrics
	redisErrors     int64
	luaScriptErrors int64

	// Performance metrics - using atomic operations for thread safety
	totalLatency int64 // nanoseconds
	requestCount int64
	maxLatency   int64 // nanoseconds

	// Time tracking
	lastSkewCheck    int64 // unix timestamp
	lastDetectedSkew int64 // nanoseconds

	// Channel for async metric updates
	updateChan chan metricUpdate
	stopChan   chan struct{}
}

// metricUpdate represents a single metric update.
type metricUpdate struct {
	Type     updateType
	Decision *limiter.Decision
	Latency  time.Duration
	Error    error
	SkewInfo *limiter.SkewInfo
}

type updateType int

const (
	updateRequest updateType = iota
	updateSkewCheck
)

// NewLockFreeMetrics creates a new lock-free metrics collector.
func NewLockFreeMetrics() *LockFreeMetrics {
	m := &LockFreeMetrics{
		updateChan: make(chan metricUpdate, 10000), // Large buffer for high throughput
		stopChan:   make(chan struct{}),
	}

	// Start background goroutine to process metric updates
	go m.processUpdates()

	return m
}

// RecordRequest records a rate limiting request (non-blocking).
func (m *LockFreeMetrics) RecordRequest(decision limiter.Decision, latency time.Duration, err error) {
	select {
	case m.updateChan <- metricUpdate{
		Type:     updateRequest,
		Decision: &decision,
		Latency:  latency,
		Error:    err,
	}:
		// Successfully queued
	default:
		// Channel full, update counters directly (fallback)
		m.recordRequestDirect(decision, latency, err)
	}
}

// RecordSkewCheck records a skew detection check (non-blocking).
func (m *LockFreeMetrics) RecordSkewCheck(skewInfo limiter.SkewInfo) {
	select {
	case m.updateChan <- metricUpdate{
		Type:     updateSkewCheck,
		SkewInfo: &skewInfo,
	}:
		// Successfully queued
	default:
		// Channel full, update counters directly (fallback)
		m.recordSkewCheckDirect(skewInfo)
	}
}

// processUpdates processes metric updates in the background.
func (m *LockFreeMetrics) processUpdates() {
	for {
		select {
		case update := <-m.updateChan:
			m.processUpdate(update)
		case <-m.stopChan:
			return
		}
	}
}

// processUpdate processes a single metric update.
func (m *LockFreeMetrics) processUpdate(update metricUpdate) {
	switch update.Type {
	case updateRequest:
		m.recordRequestDirect(*update.Decision, update.Latency, update.Error)
	case updateSkewCheck:
		m.recordSkewCheckDirect(*update.SkewInfo)
	}
}

// recordRequestDirect records a request directly using atomic operations.
func (m *LockFreeMetrics) recordRequestDirect(decision limiter.Decision, latency time.Duration, err error) {
	atomic.AddInt64(&m.totalRequests, 1)
	atomic.AddInt64(&m.totalLatency, int64(latency))
	atomic.AddInt64(&m.requestCount, 1)

	if err != nil {
		atomic.AddInt64(&m.redisErrors, 1)
		return
	}

	if decision.Allowed {
		atomic.AddInt64(&m.allowedRequests, 1)
		atomic.AddInt64(&m.consumedTokens, 1)
	} else {
		atomic.AddInt64(&m.deniedRequests, 1)
	}

	// Update max latency using compare-and-swap
	latencyNanos := int64(latency)
	for {
		current := atomic.LoadInt64(&m.maxLatency)
		if latencyNanos <= current {
			break
		}
		if atomic.CompareAndSwapInt64(&m.maxLatency, current, latencyNanos) {
			break
		}
	}
}

// recordSkewCheckDirect records a skew check directly using atomic operations.
func (m *LockFreeMetrics) recordSkewCheckDirect(skewInfo limiter.SkewInfo) {
	atomic.AddInt64(&m.skewChecks, 1)
	atomic.StoreInt64(&m.lastSkewCheck, time.Now().Unix())
	atomic.StoreInt64(&m.lastDetectedSkew, int64(skewInfo.DetectedSkew))

	if skewInfo.IsValid && (skewInfo.DetectedSkew > 100*time.Millisecond || skewInfo.DetectedSkew < -100*time.Millisecond) {
		atomic.AddInt64(&m.skewDetections, 1)
		atomic.AddInt64(&m.excessiveSkewCount, 1)
	}
}

// GetSnapshot returns a snapshot of current metrics (lock-free).
func (m *LockFreeMetrics) GetSnapshot() MetricsSnapshot {
	totalRequests := atomic.LoadInt64(&m.totalRequests)
	allowedRequests := atomic.LoadInt64(&m.allowedRequests)
	deniedRequests := atomic.LoadInt64(&m.deniedRequests)
	totalLatency := atomic.LoadInt64(&m.totalLatency)
	requestCount := atomic.LoadInt64(&m.requestCount)
	maxLatency := atomic.LoadInt64(&m.maxLatency)
	skewChecks := atomic.LoadInt64(&m.skewChecks)
	skewDetections := atomic.LoadInt64(&m.skewDetections)
	redisErrors := atomic.LoadInt64(&m.redisErrors)
	lastSkewCheck := atomic.LoadInt64(&m.lastSkewCheck)
	lastDetectedSkew := atomic.LoadInt64(&m.lastDetectedSkew)

	// Calculate derived metrics
	var avgLatency time.Duration
	var denyRate float64

	if requestCount > 0 {
		avgLatency = time.Duration(totalLatency / requestCount)
	}

	if totalRequests > 0 {
		denyRate = float64(deniedRequests) / float64(totalRequests)
	}

	return MetricsSnapshot{
		TotalRequests:      totalRequests,
		AllowedRequests:    allowedRequests,
		DeniedRequests:     deniedRequests,
		TotalTokens:        atomic.LoadInt64(&m.totalTokens),
		ConsumedTokens:     atomic.LoadInt64(&m.consumedTokens),
		SkewChecks:         skewChecks,
		SkewDetections:     skewDetections,
		ExcessiveSkewCount: atomic.LoadInt64(&m.excessiveSkewCount),
		LastSkewCheck:      time.Unix(lastSkewCheck, 0),
		LastDetectedSkew:   time.Duration(lastDetectedSkew),
		RedisErrors:        redisErrors,
		LuaScriptErrors:    atomic.LoadInt64(&m.luaScriptErrors),
		AvgLatency:         avgLatency,
		MaxLatency:         time.Duration(maxLatency),
		DenyRate:           denyRate,
	}
}

// Reset resets all metrics to zero (lock-free).
func (m *LockFreeMetrics) Reset() {
	atomic.StoreInt64(&m.totalRequests, 0)
	atomic.StoreInt64(&m.allowedRequests, 0)
	atomic.StoreInt64(&m.deniedRequests, 0)
	atomic.StoreInt64(&m.totalTokens, 0)
	atomic.StoreInt64(&m.consumedTokens, 0)
	atomic.StoreInt64(&m.skewChecks, 0)
	atomic.StoreInt64(&m.skewDetections, 0)
	atomic.StoreInt64(&m.excessiveSkewCount, 0)
	atomic.StoreInt64(&m.redisErrors, 0)
	atomic.StoreInt64(&m.luaScriptErrors, 0)
	atomic.StoreInt64(&m.totalLatency, 0)
	atomic.StoreInt64(&m.requestCount, 0)
	atomic.StoreInt64(&m.maxLatency, 0)
}

// Close stops the background processing goroutine.
func (m *LockFreeMetrics) Close() {
	close(m.stopChan)
}

// GetChannelCapacity returns the current capacity of the update channel.
func (m *LockFreeMetrics) GetChannelCapacity() int {
	return len(m.updateChan)
}

// GetChannelUtilization returns the utilization percentage of the update channel.
func (m *LockFreeMetrics) GetChannelUtilization() float64 {
	return float64(len(m.updateChan)) / float64(cap(m.updateChan)) * 100.0
}
