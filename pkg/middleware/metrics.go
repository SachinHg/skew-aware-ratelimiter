package middleware

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/yourname/rl-prod/internal/config"
	"github.com/yourname/rl-prod/internal/redislimiter"
)

// MetricsHandler provides HTTP endpoints for rate limiter metrics and health checks.
type MetricsHandler struct {
	limiter *redislimiter.SkewAwareRedisLimiter
	config  *config.Config
}

// NewMetricsHandler creates a new metrics handler.
func NewMetricsHandler(limiter *redislimiter.SkewAwareRedisLimiter, cfg *config.Config) *MetricsHandler {
	return &MetricsHandler{
		limiter: limiter,
		config:  cfg,
	}
}

// ServeHTTP implements http.Handler interface.
func (mh *MetricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Check authentication for monitoring endpoints
	if !mh.authenticate(r) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	switch r.URL.Path {
	case "/metrics":
		mh.handleMetrics(w, r)
	case "/health":
		mh.handleHealth(w, r)
	case "/skew":
		mh.handleSkewInfo(w, r)
	default:
		http.NotFound(w, r)
	}
}

// authenticate checks if the request is authorized to access monitoring endpoints.
func (mh *MetricsHandler) authenticate(r *http.Request) bool {
	// Skip authentication if metrics are disabled
	if !mh.config.Monitoring.EnableMetrics {
		return false
	}

	// Check for authorization header
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return false
	}

	// Simple token-based authentication (in production, use JWT or OAuth)
	expectedToken := "Bearer " + mh.config.Monitoring.AuthToken
	return authHeader == expectedToken
}

// handleMetrics returns rate limiter metrics in JSON format.
func (mh *MetricsHandler) handleMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	metrics := mh.limiter.GetMetrics()

	// Get circuit breaker stats
	circuitStats := mh.limiter.GetCircuitBreakerStats()

	// Get performance metrics
	perfMetrics := mh.limiter.GetPerformanceMetrics()

	// Get cache statistics
	cacheStats := mh.limiter.GetCacheStats()

	response := map[string]interface{}{
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"metrics":   metrics,
		"circuit_breaker": map[string]interface{}{
			"state":             circuitStats.State.String(),
			"failures":          circuitStats.Failures,
			"successes":         circuitStats.Successes,
			"failure_rate":      circuitStats.FailureRate,
			"last_failure":      circuitStats.LastFailure.Format(time.RFC3339),
			"last_state_change": circuitStats.LastStateChange.Format(time.RFC3339),
		},
		"performance": map[string]interface{}{
			"health_score":        perfMetrics.HealthScore,
			"performance_grade":   perfMetrics.PerformanceGrade,
			"requests_per_second": perfMetrics.RequestsPerSecond,
			"avg_processing_time": perfMetrics.AvgProcessingTime.String(),
			"max_processing_time": perfMetrics.MaxProcessingTime.String(),
			"error_rate":          perfMetrics.ErrorRate,
			"memory_usage":        perfMetrics.MemoryUsage,
			"active_keys":         perfMetrics.ActiveKeys,
		},
		"cache": map[string]interface{}{
			"size":        cacheStats.Size,
			"max_size":    cacheStats.MaxSize,
			"hits":        cacheStats.Hits,
			"misses":      cacheStats.Misses,
			"hit_rate":    cacheStats.HitRate,
			"evictions":   cacheStats.Evictions,
			"cleanups":    cacheStats.Cleanups,
			"utilization": cacheStats.Utilization,
		},
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode metrics", http.StatusInternalServerError)
		return
	}
}

// handleHealth returns health status of the rate limiter.
func (mh *MetricsHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	skewInfo := mh.limiter.GetSkewInfo()
	metrics := mh.limiter.GetMetrics()

	// Get circuit breaker stats
	circuitStats := mh.limiter.GetCircuitBreakerStats()

	// Determine health status based on metrics and circuit breaker
	status := "healthy"
	if circuitStats.State.String() == "open" {
		status = "unhealthy"
	} else if circuitStats.State.String() == "half-open" || metrics.RedisErrors > 0 {
		status = "degraded"
	} else if skewInfo.IsValid && (skewInfo.DetectedSkew > 500*time.Millisecond || skewInfo.DetectedSkew < -500*time.Millisecond) {
		status = "warning"
	}

	response := map[string]interface{}{
		"status":    status,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"skew": map[string]interface{}{
			"detected": skewInfo.DetectedSkew.String(),
			"valid":    skewInfo.IsValid,
			"checked":  skewInfo.LastChecked.Format(time.RFC3339),
		},
		"summary": map[string]interface{}{
			"total_requests":   metrics.TotalRequests,
			"allowed_requests": metrics.AllowedRequests,
			"denied_requests":  metrics.DeniedRequests,
			"deny_rate":        metrics.DenyRate,
			"avg_latency":      metrics.AvgLatency.String(),
			"redis_errors":     metrics.RedisErrors,
		},
		"circuit_breaker": map[string]interface{}{
			"state":        circuitStats.State.String(),
			"failures":     circuitStats.Failures,
			"successes":    circuitStats.Successes,
			"failure_rate": circuitStats.FailureRate,
		},
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode health status", http.StatusInternalServerError)
		return
	}
}

// handleSkewInfo returns detailed skew detection information.
func (mh *MetricsHandler) handleSkewInfo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	skewInfo := mh.limiter.GetSkewInfo()
	metrics := mh.limiter.GetMetrics()

	response := map[string]interface{}{
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"skew_info": map[string]interface{}{
			"detected_skew":    skewInfo.DetectedSkew.String(),
			"detected_skew_ms": skewInfo.DetectedSkew.Milliseconds(),
			"last_checked":     skewInfo.LastChecked.Format(time.RFC3339),
			"redis_time":       skewInfo.RedisTime.Format(time.RFC3339),
			"client_time":      skewInfo.ClientTime.Format(time.RFC3339),
			"is_valid":         skewInfo.IsValid,
		},
		"skew_metrics": map[string]interface{}{
			"total_checks":         metrics.SkewChecks,
			"detections":           metrics.SkewDetections,
			"excessive_skew_count": metrics.ExcessiveSkewCount,
			"detection_rate":       metrics.SkewDetectionRate,
		},
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode skew info", http.StatusInternalServerError)
		return
	}
}
