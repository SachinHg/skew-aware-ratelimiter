package monitoring

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// PerformanceMonitor provides comprehensive performance monitoring for the rate limiter.
type PerformanceMonitor struct {
	// Redis connection metrics
	redisConnections     int64
	redisConnectionsUsed int64
	redisLatency         int64 // nanoseconds
	redisErrors          int64
	redisCommands        int64

	// Rate limiting metrics
	requestsPerSecond int64
	tokensPerSecond   int64
	denialsPerSecond  int64

	// Memory usage metrics
	memoryUsage int64
	activeKeys  int64

	// Performance counters
	avgProcessingTime int64 // nanoseconds
	maxProcessingTime int64 // nanoseconds
	minProcessingTime int64 // nanoseconds

	// Throughput metrics
	totalThroughput int64
	peakThroughput  int64

	// Error rates
	errorRate           float64
	circuitBreakerTrips int64

	// System metrics
	cpuUsage int64
	gcPauses int64

	// Time tracking
	lastUpdate time.Time
	startTime  time.Time

	// Configuration
	sampleRate     float64
	updateInterval time.Duration

	// Channels for async updates
	updateChan chan performanceUpdate
	stopChan   chan struct{}

	mu sync.RWMutex
}

// performanceUpdate represents a performance metric update.
type performanceUpdate struct {
	Type     performanceUpdateType
	Value    int64
	Duration time.Duration
	Error    error
	Metadata map[string]interface{}
}

type performanceUpdateType int

const (
	updateRedisLatency performanceUpdateType = iota
	updateRedisError
	updateRedisCommand
	updateRequestProcessed
	updateTokenConsumed
	updateDenial
	updateCircuitBreakerTrip
	updateMemoryUsage
	updateActiveKeys
)

// PerformanceSnapshot contains a snapshot of performance metrics.
type PerformanceSnapshot struct {
	Timestamp time.Time `json:"timestamp"`

	// Redis metrics
	RedisConnections     int64         `json:"redis_connections"`
	RedisConnectionsUsed int64         `json:"redis_connections_used"`
	RedisLatency         time.Duration `json:"redis_latency"`
	RedisErrors          int64         `json:"redis_errors"`
	RedisCommands        int64         `json:"redis_commands"`

	// Rate limiting metrics
	RequestsPerSecond int64 `json:"requests_per_second"`
	TokensPerSecond   int64 `json:"tokens_per_second"`
	DenialsPerSecond  int64 `json:"denials_per_second"`

	// Memory metrics
	MemoryUsage int64 `json:"memory_usage_bytes"`
	ActiveKeys  int64 `json:"active_keys"`

	// Performance metrics
	AvgProcessingTime time.Duration `json:"avg_processing_time"`
	MaxProcessingTime time.Duration `json:"max_processing_time"`
	MinProcessingTime time.Duration `json:"min_processing_time"`

	// Throughput metrics
	TotalThroughput   int64 `json:"total_throughput"`
	PeakThroughput    int64 `json:"peak_throughput"`
	CurrentThroughput int64 `json:"current_throughput"`

	// Error metrics
	ErrorRate           float64 `json:"error_rate"`
	CircuitBreakerTrips int64   `json:"circuit_breaker_trips"`

	// System metrics
	CPUUsage float64 `json:"cpu_usage_percent"`
	GCPauses int64   `json:"gc_pauses"`

	// Health indicators
	HealthScore      float64 `json:"health_score"`
	PerformanceGrade string  `json:"performance_grade"`
}

// NewPerformanceMonitor creates a new performance monitor.
func NewPerformanceMonitor(sampleRate float64, updateInterval time.Duration) *PerformanceMonitor {
	if sampleRate <= 0 {
		sampleRate = 1.0 // Sample all events by default
	}
	if updateInterval <= 0 {
		updateInterval = 1 * time.Second
	}

	pm := &PerformanceMonitor{
		sampleRate:     sampleRate,
		updateInterval: updateInterval,
		updateChan:     make(chan performanceUpdate, 10000),
		stopChan:       make(chan struct{}),
		startTime:      time.Now(),
		lastUpdate:     time.Now(),
	}

	// Start background processing
	go pm.processUpdates()
	go pm.periodicUpdate()

	return pm
}

// RecordRedisOperation records a Redis operation.
func (pm *PerformanceMonitor) RecordRedisOperation(latency time.Duration, err error) {
	atomic.AddInt64(&pm.redisCommands, 1)

	if err != nil {
		atomic.AddInt64(&pm.redisErrors, 1)
	}

	// Update latency using atomic operations
	latencyNanos := int64(latency)
	for {
		current := atomic.LoadInt64(&pm.redisLatency)
		if latencyNanos <= current {
			break
		}
		if atomic.CompareAndSwapInt64(&pm.redisLatency, current, latencyNanos) {
			break
		}
	}
}

// RecordRequestProcessed records a processed request.
func (pm *PerformanceMonitor) RecordRequestProcessed(processingTime time.Duration, tokensConsumed int64, denied bool) {
	atomic.AddInt64(&pm.requestsPerSecond, 1)
	atomic.AddInt64(&pm.tokensPerSecond, tokensConsumed)

	if denied {
		atomic.AddInt64(&pm.denialsPerSecond, 1)
	}

	// Update processing time metrics
	processingNanos := int64(processingTime)

	// Update average processing time
	for {
		current := atomic.LoadInt64(&pm.avgProcessingTime)
		newAvg := (current + processingNanos) / 2
		if atomic.CompareAndSwapInt64(&pm.avgProcessingTime, current, newAvg) {
			break
		}
	}

	// Update max processing time
	for {
		current := atomic.LoadInt64(&pm.maxProcessingTime)
		if processingNanos <= current {
			break
		}
		if atomic.CompareAndSwapInt64(&pm.maxProcessingTime, current, processingNanos) {
			break
		}
	}

	// Update min processing time
	for {
		current := atomic.LoadInt64(&pm.minProcessingTime)
		if current == 0 || processingNanos < current {
			if atomic.CompareAndSwapInt64(&pm.minProcessingTime, current, processingNanos) {
				break
			}
		} else {
			break
		}
	}
}

// RecordCircuitBreakerTrip records a circuit breaker trip.
func (pm *PerformanceMonitor) RecordCircuitBreakerTrip() {
	atomic.AddInt64(&pm.circuitBreakerTrips, 1)
}

// RecordMemoryUsage records current memory usage.
func (pm *PerformanceMonitor) RecordMemoryUsage(usage int64) {
	atomic.StoreInt64(&pm.memoryUsage, usage)
}

// RecordActiveKeys records the number of active keys.
func (pm *PerformanceMonitor) RecordActiveKeys(count int64) {
	atomic.StoreInt64(&pm.activeKeys, count)
}

// GetSnapshot returns a snapshot of current performance metrics.
func (pm *PerformanceMonitor) GetSnapshot() PerformanceSnapshot {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	now := time.Now()
	uptime := now.Sub(pm.startTime)

	// Calculate throughput
	totalRequests := atomic.LoadInt64(&pm.requestsPerSecond)
	currentThroughput := float64(totalRequests) / uptime.Seconds()

	// Calculate error rate
	totalErrors := atomic.LoadInt64(&pm.redisErrors)
	totalCommands := atomic.LoadInt64(&pm.redisCommands)
	var errorRate float64
	if totalCommands > 0 {
		errorRate = float64(totalErrors) / float64(totalCommands)
	}

	// Calculate health score (0-100)
	healthScore := pm.calculateHealthScore()
	performanceGrade := pm.calculatePerformanceGrade(healthScore)

	return PerformanceSnapshot{
		Timestamp:            now,
		RedisConnections:     atomic.LoadInt64(&pm.redisConnections),
		RedisConnectionsUsed: atomic.LoadInt64(&pm.redisConnectionsUsed),
		RedisLatency:         time.Duration(atomic.LoadInt64(&pm.redisLatency)),
		RedisErrors:          totalErrors,
		RedisCommands:        totalCommands,
		RequestsPerSecond:    atomic.LoadInt64(&pm.requestsPerSecond),
		TokensPerSecond:      atomic.LoadInt64(&pm.tokensPerSecond),
		DenialsPerSecond:     atomic.LoadInt64(&pm.denialsPerSecond),
		MemoryUsage:          atomic.LoadInt64(&pm.memoryUsage),
		ActiveKeys:           atomic.LoadInt64(&pm.activeKeys),
		AvgProcessingTime:    time.Duration(atomic.LoadInt64(&pm.avgProcessingTime)),
		MaxProcessingTime:    time.Duration(atomic.LoadInt64(&pm.maxProcessingTime)),
		MinProcessingTime:    time.Duration(atomic.LoadInt64(&pm.minProcessingTime)),
		TotalThroughput:      totalRequests,
		PeakThroughput:       atomic.LoadInt64(&pm.peakThroughput),
		CurrentThroughput:    int64(currentThroughput),
		ErrorRate:            errorRate,
		CircuitBreakerTrips:  atomic.LoadInt64(&pm.circuitBreakerTrips),
		CPUUsage:             float64(atomic.LoadInt64(&pm.cpuUsage)),
		GCPauses:             atomic.LoadInt64(&pm.gcPauses),
		HealthScore:          healthScore,
		PerformanceGrade:     performanceGrade,
	}
}

// calculateHealthScore calculates a health score from 0-100.
func (pm *PerformanceMonitor) calculateHealthScore() float64 {
	score := 100.0

	// Deduct points for high error rate
	errorRate := pm.calculateErrorRate()
	if errorRate > 0.05 { // 5% error rate
		score -= (errorRate - 0.05) * 1000 // Deduct 10 points per 1% over 5%
	}

	// Deduct points for high latency
	avgLatency := time.Duration(atomic.LoadInt64(&pm.avgProcessingTime))
	if avgLatency > 10*time.Millisecond {
		score -= float64(avgLatency-10*time.Millisecond) / float64(time.Millisecond) * 0.1
	}

	// Deduct points for circuit breaker trips
	circuitBreakerTrips := atomic.LoadInt64(&pm.circuitBreakerTrips)
	if circuitBreakerTrips > 0 {
		score -= float64(circuitBreakerTrips) * 5 // 5 points per trip
	}

	// Deduct points for high memory usage
	memoryUsage := atomic.LoadInt64(&pm.memoryUsage)
	if memoryUsage > 100*1024*1024 { // 100MB
		score -= float64(memoryUsage-100*1024*1024) / float64(1024*1024) * 0.01
	}

	if score < 0 {
		score = 0
	}

	return score
}

// calculatePerformanceGrade calculates a performance grade based on health score.
func (pm *PerformanceMonitor) calculatePerformanceGrade(healthScore float64) string {
	switch {
	case healthScore >= 90:
		return "A"
	case healthScore >= 80:
		return "B"
	case healthScore >= 70:
		return "C"
	case healthScore >= 60:
		return "D"
	default:
		return "F"
	}
}

// calculateErrorRate calculates the current error rate.
func (pm *PerformanceMonitor) calculateErrorRate() float64 {
	totalErrors := atomic.LoadInt64(&pm.redisErrors)
	totalCommands := atomic.LoadInt64(&pm.redisCommands)

	if totalCommands == 0 {
		return 0.0
	}

	return float64(totalErrors) / float64(totalCommands)
}

// processUpdates processes performance updates in the background.
func (pm *PerformanceMonitor) processUpdates() {
	ticker := time.NewTicker(pm.updateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			pm.updateMetrics()
		case <-pm.stopChan:
			return
		}
	}
}

// periodicUpdate performs periodic metric updates.
func (pm *PerformanceMonitor) periodicUpdate() {
	for {
		select {
		case <-time.After(pm.updateInterval):
			pm.updateMetrics()
		case <-pm.stopChan:
			return
		}
	}
}

// updateMetrics updates internal metrics.
func (pm *PerformanceMonitor) updateMetrics() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	now := time.Now()

	// Update throughput metrics
	currentRequests := atomic.LoadInt64(&pm.requestsPerSecond)
	if currentRequests > atomic.LoadInt64(&pm.peakThroughput) {
		atomic.StoreInt64(&pm.peakThroughput, currentRequests)
	}

	pm.lastUpdate = now
}

// Close stops the performance monitor.
func (pm *PerformanceMonitor) Close() {
	close(pm.stopChan)
}

// MonitorRedisClient wraps a Redis client to monitor its operations.
func (pm *PerformanceMonitor) MonitorRedisClient(client *redis.Client) *redis.Client {
	// This would require implementing a Redis client wrapper
	// For now, we'll provide the monitoring interface
	return client
}

// GetRedisStats returns Redis-specific statistics.
func (pm *PerformanceMonitor) GetRedisStats() map[string]interface{} {
	return map[string]interface{}{
		"connections":      atomic.LoadInt64(&pm.redisConnections),
		"connections_used": atomic.LoadInt64(&pm.redisConnectionsUsed),
		"latency":          time.Duration(atomic.LoadInt64(&pm.redisLatency)),
		"errors":           atomic.LoadInt64(&pm.redisErrors),
		"commands":         atomic.LoadInt64(&pm.redisCommands),
		"error_rate":       pm.calculateErrorRate(),
	}
}
