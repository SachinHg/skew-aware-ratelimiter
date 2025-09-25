package metrics

import (
	"sync"
	"time"

	"github.com/yourname/rl-prod/internal/limiter"
)

// MetricsCollector defines the interface for metrics collection.
type MetricsCollector interface {
	RecordRequest(decision limiter.Decision, latency time.Duration, err error)
	RecordSkewCheck(skewInfo limiter.SkewInfo)
	GetSnapshot() MetricsSnapshot
	Reset()
}

// Metrics collects rate limiting and skew detection metrics (thread-safe with mutex).
type Metrics struct {
	mu sync.RWMutex

	// Rate limiting metrics
	TotalRequests   int64
	AllowedRequests int64
	DeniedRequests  int64
	TotalTokens     int64
	ConsumedTokens  int64

	// Skew detection metrics
	SkewChecks         int64
	SkewDetections     int64
	ExcessiveSkewCount int64
	LastSkewCheck      time.Time
	LastDetectedSkew   time.Duration

	// Error metrics
	RedisErrors     int64
	LuaScriptErrors int64

	// Performance metrics
	AvgLatency   time.Duration
	MaxLatency   time.Duration
	TotalLatency time.Duration
	RequestCount int64
}

// NewMetrics creates a new metrics collector.
func NewMetrics() *Metrics {
	return &Metrics{}
}

// RecordRequest records a rate limiting request.
func (m *Metrics) RecordRequest(decision limiter.Decision, latency time.Duration, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.TotalRequests++
	m.TotalLatency += latency
	m.RequestCount++

	if err != nil {
		m.RedisErrors++
		return
	}

	if decision.Allowed {
		m.AllowedRequests++
		m.ConsumedTokens += 1 // Assuming 1 token per request
	} else {
		m.DeniedRequests++
	}

	// Update latency metrics
	if m.RequestCount == 1 {
		m.AvgLatency = latency
		m.MaxLatency = latency
	} else {
		m.AvgLatency = m.TotalLatency / time.Duration(m.RequestCount)
		if latency > m.MaxLatency {
			m.MaxLatency = latency
		}
	}
}

// RecordSkewCheck records a skew detection check.
func (m *Metrics) RecordSkewCheck(skewInfo limiter.SkewInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.SkewChecks++
	m.LastSkewCheck = time.Now()
	m.LastDetectedSkew = skewInfo.DetectedSkew

	if skewInfo.IsValid && (skewInfo.DetectedSkew > 100*time.Millisecond || skewInfo.DetectedSkew < -100*time.Millisecond) {
		m.SkewDetections++
		m.ExcessiveSkewCount++
	}
}

// GetSnapshot returns a snapshot of current metrics.
func (m *Metrics) GetSnapshot() MetricsSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return MetricsSnapshot{
		TotalRequests:      m.TotalRequests,
		AllowedRequests:    m.AllowedRequests,
		DeniedRequests:     m.DeniedRequests,
		TotalTokens:        m.TotalTokens,
		ConsumedTokens:     m.ConsumedTokens,
		SkewChecks:         m.SkewChecks,
		SkewDetections:     m.SkewDetections,
		ExcessiveSkewCount: m.ExcessiveSkewCount,
		LastSkewCheck:      m.LastSkewCheck,
		LastDetectedSkew:   m.LastDetectedSkew,
		RedisErrors:        m.RedisErrors,
		LuaScriptErrors:    m.LuaScriptErrors,
		AvgLatency:         m.AvgLatency,
		MaxLatency:         m.MaxLatency,
		DenyRate:           m.calculateDenyRate(),
		SkewDetectionRate:  m.calculateSkewDetectionRate(),
	}
}

// calculateDenyRate calculates the request denial rate.
func (m *Metrics) calculateDenyRate() float64 {
	if m.TotalRequests == 0 {
		return 0.0
	}
	return float64(m.DeniedRequests) / float64(m.TotalRequests)
}

// calculateSkewDetectionRate calculates the skew detection rate.
func (m *Metrics) calculateSkewDetectionRate() float64 {
	if m.SkewChecks == 0 {
		return 0.0
	}
	return float64(m.SkewDetections) / float64(m.SkewChecks)
}

// MetricsSnapshot is an immutable snapshot of metrics.
type MetricsSnapshot struct {
	TotalRequests      int64
	AllowedRequests    int64
	DeniedRequests     int64
	TotalTokens        int64
	ConsumedTokens     int64
	SkewChecks         int64
	SkewDetections     int64
	ExcessiveSkewCount int64
	LastSkewCheck      time.Time
	LastDetectedSkew   time.Duration
	RedisErrors        int64
	LuaScriptErrors    int64
	AvgLatency         time.Duration
	MaxLatency         time.Duration
	DenyRate           float64
	SkewDetectionRate  float64
}

// Reset resets all metrics to zero.
func (m *Metrics) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.TotalRequests = 0
	m.AllowedRequests = 0
	m.DeniedRequests = 0
	m.TotalTokens = 0
	m.ConsumedTokens = 0
	m.SkewChecks = 0
	m.SkewDetections = 0
	m.ExcessiveSkewCount = 0
	m.RedisErrors = 0
	m.LuaScriptErrors = 0
	m.AvgLatency = 0
	m.MaxLatency = 0
	m.TotalLatency = 0
	m.RequestCount = 0
}
