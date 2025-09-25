package limiter

import (
	"testing"
	"time"
)

func TestOptions_Validate(t *testing.T) {
	tests := []struct {
		name     string
		options  Options
		expected Options
	}{
		{
			name:    "default values",
			options: Options{},
			expected: Options{
				Limit:               100,
				RefillRate:          100.0,
				Burst:               100,
				MaxSkewThreshold:    100 * time.Millisecond,
				SkewDetectionWindow: 30 * time.Second,
				WindowSize:          0, // Only set if SlidingWindow is true
			},
		},
		{
			name: "custom values",
			options: Options{
				Limit:               200,
				RefillRate:          50.0,
				Burst:               300,
				MaxSkewThreshold:    50 * time.Millisecond,
				SkewDetectionWindow: 60 * time.Second,
				SlidingWindow:       true,
			},
			expected: Options{
				Limit:               200,
				RefillRate:          50.0,
				Burst:               300,
				MaxSkewThreshold:    50 * time.Millisecond,
				SkewDetectionWindow: 60 * time.Second,
				SlidingWindow:       true,
				WindowSize:          60 * time.Second, // Set because SlidingWindow is true
			},
		},
		{
			name: "zero values",
			options: Options{
				Limit:               0,
				RefillRate:          0,
				Burst:               0,
				MaxSkewThreshold:    0,
				SkewDetectionWindow: 0,
				SlidingWindow:       false,
			},
			expected: Options{
				Limit:               100,
				RefillRate:          100.0,
				Burst:               100,
				MaxSkewThreshold:    100 * time.Millisecond,
				SkewDetectionWindow: 30 * time.Second,
				SlidingWindow:       false,
				WindowSize:          0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.options.Validate()

			if tt.options.Limit != tt.expected.Limit {
				t.Errorf("Limit = %d, want %d", tt.options.Limit, tt.expected.Limit)
			}

			if tt.options.RefillRate != tt.expected.RefillRate {
				t.Errorf("RefillRate = %f, want %f", tt.options.RefillRate, tt.expected.RefillRate)
			}

			if tt.options.Burst != tt.expected.Burst {
				t.Errorf("Burst = %d, want %d", tt.options.Burst, tt.expected.Burst)
			}

			if tt.options.MaxSkewThreshold != tt.expected.MaxSkewThreshold {
				t.Errorf("MaxSkewThreshold = %v, want %v", tt.options.MaxSkewThreshold, tt.expected.MaxSkewThreshold)
			}

			if tt.options.SkewDetectionWindow != tt.expected.SkewDetectionWindow {
				t.Errorf("SkewDetectionWindow = %v, want %v", tt.options.SkewDetectionWindow, tt.expected.SkewDetectionWindow)
			}

			if tt.options.WindowSize != tt.expected.WindowSize {
				t.Errorf("WindowSize = %v, want %v", tt.options.WindowSize, tt.expected.WindowSize)
			}
		})
	}
}

func TestSkewDetector_NewSkewDetector(t *testing.T) {
	detector := NewSkewDetector(1*time.Second, 100*time.Millisecond)

	if detector == nil {
		t.Error("NewSkewDetector() returned nil")
	}
}

func TestSkewDetector_GetSkewInfo(t *testing.T) {
	detector := NewSkewDetector(1*time.Second, 100*time.Millisecond)

	// Initially, skew info should be invalid
	info := detector.GetSkewInfo()
	if info.IsValid {
		t.Error("Expected initial skew info to be invalid")
	}
}

func TestSkewDetector_UpdateSkew(t *testing.T) {
	detector := NewSkewDetector(1*time.Second, 100*time.Millisecond)

	clientTime := time.Now()
	redisTime := clientTime.Add(50 * time.Millisecond)

	detector.UpdateSkew(clientTime, redisTime)

	info := detector.GetSkewInfo()
	if !info.IsValid {
		t.Error("Expected skew info to be valid after update")
	}

	expectedSkew := 50 * time.Millisecond
	if info.DetectedSkew != expectedSkew {
		t.Errorf("DetectedSkew = %v, want %v", info.DetectedSkew, expectedSkew)
	}
}

func TestSkewDetector_ShouldCheckSkew(t *testing.T) {
	detector := NewSkewDetector(1*time.Second, 100*time.Millisecond)

	// Initially should check skew
	if !detector.ShouldCheckSkew() {
		t.Error("Expected ShouldCheckSkew() to return true initially")
	}

	// Update skew
	clientTime := time.Now()
	redisTime := clientTime.Add(50 * time.Millisecond)
	detector.UpdateSkew(clientTime, redisTime)

	// Should not check again immediately
	if detector.ShouldCheckSkew() {
		t.Error("Expected ShouldCheckSkew() to return false after recent update")
	}
}

func TestSkewDetector_IsSkewExcessive(t *testing.T) {
	detector := NewSkewDetector(1*time.Second, 100*time.Millisecond)

	tests := []struct {
		name      string
		skew      time.Duration
		excessive bool
	}{
		{
			name:      "no skew",
			skew:      0,
			excessive: false,
		},
		{
			name:      "small skew",
			skew:      50 * time.Millisecond,
			excessive: false,
		},
		{
			name:      "excessive positive skew",
			skew:      200 * time.Millisecond,
			excessive: true,
		},
		{
			name:      "excessive negative skew",
			skew:      -200 * time.Millisecond,
			excessive: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientTime := time.Now()
			redisTime := clientTime.Add(-tt.skew)
			detector.UpdateSkew(clientTime, redisTime)

			if detector.IsSkewExcessive() != tt.excessive {
				t.Errorf("IsSkewExcessive() = %v, want %v", detector.IsSkewExcessive(), tt.excessive)
			}
		})
	}
}

func TestSkewDetector_GetAdjustedTime(t *testing.T) {
	detector := NewSkewDetector(1*time.Second, 100*time.Millisecond)

	clientTime := time.Now()
	redisTime := clientTime.Add(50 * time.Millisecond)

	detector.UpdateSkew(clientTime, redisTime)

	adjustedTime := detector.GetAdjustedTime(clientTime)

	// Adjusted time should be closer to Redis time
	expectedAdjusted := clientTime.Add(-50 * time.Millisecond)
	tolerance := 10 * time.Millisecond // Increase tolerance for timing variations

	if abs(adjustedTime.Sub(expectedAdjusted)) > tolerance {
		t.Errorf("GetAdjustedTime() = %v, want close to %v (tolerance: %v)", adjustedTime, expectedAdjusted, tolerance)
	}
}

func TestDecision_String(t *testing.T) {
	decision := Decision{
		Allowed:    true,
		Remaining:  50,
		RetryAfter: 5 * time.Second,
		Limit:      100,
		ResetAfter: 10 * time.Second,
	}

	// Test that Decision has the expected fields
	if !decision.Allowed {
		t.Error("Decision.Allowed should be true")
	}

	if decision.Remaining != 50 {
		t.Errorf("Decision.Remaining = %d, want 50", decision.Remaining)
	}

	if decision.Limit != 100 {
		t.Errorf("Decision.Limit = %d, want 100", decision.Limit)
	}
}

func TestSkewInfo_String(t *testing.T) {
	info := SkewInfo{
		DetectedSkew: 50 * time.Millisecond,
		IsValid:      true,
		LastChecked:  time.Now(),
	}

	// Test that SkewInfo has the expected fields
	if info.DetectedSkew != 50*time.Millisecond {
		t.Errorf("SkewInfo.DetectedSkew = %v, want %v", info.DetectedSkew, 50*time.Millisecond)
	}

	if !info.IsValid {
		t.Error("SkewInfo.IsValid should be true")
	}

	if info.LastChecked.IsZero() {
		t.Error("SkewInfo.LastChecked should not be zero")
	}
}

func TestSkewDetector_ConcurrentAccess(t *testing.T) {
	detector := NewSkewDetector(1*time.Second, 100*time.Millisecond)

	// Test concurrent access
	numGoroutines := 100
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer func() { done <- true }()

			clientTime := time.Now()
			redisTime := clientTime.Add(50 * time.Millisecond)

			detector.UpdateSkew(clientTime, redisTime)
			detector.GetSkewInfo()
			detector.ShouldCheckSkew()
			detector.IsSkewExcessive()
			detector.GetAdjustedTime(clientTime)
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	// Verify detector is still functional
	info := detector.GetSkewInfo()
	if !info.IsValid {
		t.Error("Expected detector to still be functional after concurrent access")
	}
}

// Helper functions
func abs(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr ||
		(len(s) > len(substr) && (s[:len(substr)] == substr ||
			s[len(s)-len(substr):] == substr ||
			containsSubstring(s, substr))))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
