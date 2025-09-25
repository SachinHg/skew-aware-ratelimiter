package metrics

import (
	"sync"
	"testing"
	"time"

	"github.com/yourname/rl-prod/internal/limiter"
)

func TestMetrics_RecordRequest(t *testing.T) {
	metrics := NewMetrics()

	tests := []struct {
		name     string
		decision limiter.Decision
		latency  time.Duration
		err      error
	}{
		{
			name: "allowed request",
			decision: limiter.Decision{
				Allowed:   true,
				Remaining: 50,
			},
			latency: 1 * time.Millisecond,
			err:     nil,
		},
		{
			name: "denied request",
			decision: limiter.Decision{
				Allowed:   false,
				Remaining: 0,
			},
			latency: 2 * time.Millisecond,
			err:     nil,
		},
		{
			name: "request with error",
			decision: limiter.Decision{
				Allowed:   false,
				Remaining: 0,
			},
			latency: 5 * time.Millisecond,
			err:     &mockError{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			initialTotal := metrics.TotalRequests
			initialAllowed := metrics.AllowedRequests
			initialDenied := metrics.DeniedRequests
			initialErrors := metrics.RedisErrors

			metrics.RecordRequest(tt.decision, tt.latency, tt.err)

			if metrics.TotalRequests != initialTotal+1 {
				t.Errorf("TotalRequests = %d, want %d", metrics.TotalRequests, initialTotal+1)
			}

			if tt.err != nil {
				if metrics.RedisErrors != initialErrors+1 {
					t.Errorf("RedisErrors = %d, want %d", metrics.RedisErrors, initialErrors+1)
				}
				return
			}

			if tt.decision.Allowed {
				if metrics.AllowedRequests != initialAllowed+1 {
					t.Errorf("AllowedRequests = %d, want %d", metrics.AllowedRequests, initialAllowed+1)
				}
			} else {
				if metrics.DeniedRequests != initialDenied+1 {
					t.Errorf("DeniedRequests = %d, want %d", metrics.DeniedRequests, initialDenied+1)
				}
			}
		})
	}
}

func TestMetrics_RecordSkewCheck(t *testing.T) {
	metrics := NewMetrics()

	tests := []struct {
		name     string
		skewInfo limiter.SkewInfo
	}{
		{
			name: "valid skew check",
			skewInfo: limiter.SkewInfo{
				DetectedSkew: 50 * time.Millisecond,
				IsValid:      true,
			},
		},
		{
			name: "excessive skew check",
			skewInfo: limiter.SkewInfo{
				DetectedSkew: 200 * time.Millisecond,
				IsValid:      true,
			},
		},
		{
			name: "invalid skew check",
			skewInfo: limiter.SkewInfo{
				DetectedSkew: 0,
				IsValid:      false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			initialChecks := metrics.SkewChecks
			initialDetections := metrics.SkewDetections

			metrics.RecordSkewCheck(tt.skewInfo)

			if metrics.SkewChecks != initialChecks+1 {
				t.Errorf("SkewChecks = %d, want %d", metrics.SkewChecks, initialChecks+1)
			}

			if tt.skewInfo.IsValid && (tt.skewInfo.DetectedSkew > 100*time.Millisecond || tt.skewInfo.DetectedSkew < -100*time.Millisecond) {
				if metrics.SkewDetections != initialDetections+1 {
					t.Errorf("SkewDetections = %d, want %d", metrics.SkewDetections, initialDetections+1)
				}
			}
		})
	}
}

func TestMetrics_GetSnapshot(t *testing.T) {
	metrics := NewMetrics()

	// Record some test data
	metrics.RecordRequest(limiter.Decision{Allowed: true, Remaining: 50}, 1*time.Millisecond, nil)
	metrics.RecordRequest(limiter.Decision{Allowed: false, Remaining: 0}, 2*time.Millisecond, nil)
	metrics.RecordSkewCheck(limiter.SkewInfo{DetectedSkew: 50 * time.Millisecond, IsValid: true})

	snapshot := metrics.GetSnapshot()

	if snapshot.TotalRequests != 2 {
		t.Errorf("TotalRequests = %d, want 2", snapshot.TotalRequests)
	}

	if snapshot.AllowedRequests != 1 {
		t.Errorf("AllowedRequests = %d, want 1", snapshot.AllowedRequests)
	}

	if snapshot.DeniedRequests != 1 {
		t.Errorf("DeniedRequests = %d, want 1", snapshot.DeniedRequests)
	}

	if snapshot.SkewChecks != 1 {
		t.Errorf("SkewChecks = %d, want 1", snapshot.SkewChecks)
	}
}

func TestMetrics_Reset(t *testing.T) {
	metrics := NewMetrics()

	// Record some test data
	metrics.RecordRequest(limiter.Decision{Allowed: true, Remaining: 50}, 1*time.Millisecond, nil)
	metrics.RecordSkewCheck(limiter.SkewInfo{DetectedSkew: 50 * time.Millisecond, IsValid: true})

	// Verify data exists
	if metrics.TotalRequests == 0 {
		t.Error("Expected TotalRequests to be non-zero before reset")
	}

	// Reset metrics
	metrics.Reset()

	// Verify all metrics are zero
	if metrics.TotalRequests != 0 {
		t.Errorf("TotalRequests = %d, want 0", metrics.TotalRequests)
	}

	if metrics.AllowedRequests != 0 {
		t.Errorf("AllowedRequests = %d, want 0", metrics.AllowedRequests)
	}

	if metrics.DeniedRequests != 0 {
		t.Errorf("DeniedRequests = %d, want 0", metrics.DeniedRequests)
	}

	if metrics.SkewChecks != 0 {
		t.Errorf("SkewChecks = %d, want 0", metrics.SkewChecks)
	}

	if metrics.RedisErrors != 0 {
		t.Errorf("RedisErrors = %d, want 0", metrics.RedisErrors)
	}
}

func TestMetrics_ConcurrentAccess(t *testing.T) {
	metrics := NewMetrics()
	var wg sync.WaitGroup

	// Test concurrent access
	numGoroutines := 100
	numRequests := 10

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < numRequests; j++ {
				metrics.RecordRequest(limiter.Decision{Allowed: true, Remaining: 50}, 1*time.Millisecond, nil)
				metrics.RecordSkewCheck(limiter.SkewInfo{DetectedSkew: 50 * time.Millisecond, IsValid: true})
			}
		}()
	}

	wg.Wait()

	expectedTotal := int64(numGoroutines * numRequests)
	if metrics.TotalRequests != expectedTotal {
		t.Errorf("TotalRequests = %d, want %d", metrics.TotalRequests, expectedTotal)
	}

	if metrics.AllowedRequests != expectedTotal {
		t.Errorf("AllowedRequests = %d, want %d", metrics.AllowedRequests, expectedTotal)
	}

	if metrics.SkewChecks != expectedTotal {
		t.Errorf("SkewChecks = %d, want %d", metrics.SkewChecks, expectedTotal)
	}
}

func TestLockFreeMetrics_RecordRequest(t *testing.T) {
	metrics := NewLockFreeMetrics()
	defer metrics.Close()

	tests := []struct {
		name     string
		decision limiter.Decision
		latency  time.Duration
		err      error
	}{
		{
			name: "allowed request",
			decision: limiter.Decision{
				Allowed:   true,
				Remaining: 50,
			},
			latency: 1 * time.Millisecond,
			err:     nil,
		},
		{
			name: "denied request",
			decision: limiter.Decision{
				Allowed:   false,
				Remaining: 0,
			},
			latency: 2 * time.Millisecond,
			err:     nil,
		},
		{
			name: "request with error",
			decision: limiter.Decision{
				Allowed:   false,
				Remaining: 0,
			},
			latency: 5 * time.Millisecond,
			err:     &mockError{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metrics.RecordRequest(tt.decision, tt.latency, tt.err)

			// Give some time for async processing
			time.Sleep(10 * time.Millisecond)

			snapshot := metrics.GetSnapshot()

			if snapshot.TotalRequests == 0 {
				t.Error("Expected TotalRequests to be non-zero")
			}
		})
	}
}

func TestLockFreeMetrics_ConcurrentAccess(t *testing.T) {
	metrics := NewLockFreeMetrics()
	defer metrics.Close()

	var wg sync.WaitGroup
	numGoroutines := 100
	numRequests := 10

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < numRequests; j++ {
				metrics.RecordRequest(limiter.Decision{Allowed: true, Remaining: 50}, 1*time.Millisecond, nil)
			}
		}()
	}

	wg.Wait()

	// Give time for async processing
	time.Sleep(100 * time.Millisecond)

	snapshot := metrics.GetSnapshot()
	expectedTotal := int64(numGoroutines * numRequests)

	if snapshot.TotalRequests != expectedTotal {
		t.Errorf("TotalRequests = %d, want %d", snapshot.TotalRequests, expectedTotal)
	}
}

func TestLockFreeMetrics_Reset(t *testing.T) {
	metrics := NewLockFreeMetrics()
	defer metrics.Close()

	// Record some test data
	metrics.RecordRequest(limiter.Decision{Allowed: true, Remaining: 50}, 1*time.Millisecond, nil)

	// Give time for processing
	time.Sleep(10 * time.Millisecond)

	// Verify data exists
	snapshot := metrics.GetSnapshot()
	if snapshot.TotalRequests == 0 {
		t.Error("Expected TotalRequests to be non-zero before reset")
	}

	// Reset metrics
	metrics.Reset()

	// Verify all metrics are zero
	snapshot = metrics.GetSnapshot()
	if snapshot.TotalRequests != 0 {
		t.Errorf("TotalRequests = %d, want 0", snapshot.TotalRequests)
	}
}

func TestLockFreeMetrics_ChannelUtilization(t *testing.T) {
	metrics := NewLockFreeMetrics()
	defer metrics.Close()

	// Test channel capacity
	capacity := metrics.GetChannelCapacity()
	if capacity != 0 {
		t.Errorf("Expected initial channel capacity to be 0, got %d", capacity)
	}

	// Test utilization
	utilization := metrics.GetChannelUtilization()
	if utilization != 0 {
		t.Errorf("Expected initial channel utilization to be 0, got %f", utilization)
	}
}

// mockError is a simple error implementation for testing
type mockError struct{}

func (e *mockError) Error() string {
	return "mock error"
}
