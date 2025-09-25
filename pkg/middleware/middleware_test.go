package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yourname/rl-prod/internal/limiter"
)

// mockLimiter is a mock implementation of the limiter.Limiter interface
type mockLimiter struct {
	allowFunc func(ctx context.Context, key string) (limiter.Decision, error)
}

func (m *mockLimiter) Allow(ctx context.Context, key string) (limiter.Decision, error) {
	if m.allowFunc != nil {
		return m.allowFunc(ctx, key)
	}
	return limiter.Decision{Allowed: true, Remaining: 50, Limit: 100}, nil
}

func (m *mockLimiter) AllowN(ctx context.Context, key string, n int64) (limiter.Decision, error) {
	if m.allowFunc != nil {
		return m.allowFunc(ctx, key)
	}
	return limiter.Decision{Allowed: true, Remaining: 50, Limit: 100}, nil
}

func (m *mockLimiter) GetSkewInfo() limiter.SkewInfo {
	return limiter.SkewInfo{
		DetectedSkew: 50 * time.Millisecond,
		IsValid:      true,
		LastChecked:  time.Now(),
	}
}

func (m *mockLimiter) ForceSkewCheck(ctx context.Context) error {
	return nil
}

func (m *mockLimiter) GetMetrics() interface{} {
	return struct {
		TotalRequests   int64
		AllowedRequests int64
		DeniedRequests  int64
	}{
		TotalRequests:   100,
		AllowedRequests: 95,
		DeniedRequests:  5,
	}
}

func (m *mockLimiter) ResetMetrics() {}

func (m *mockLimiter) GetCircuitBreakerStats() interface{} {
	return struct {
		State    string
		Failures int
	}{
		State:    "closed",
		Failures: 0,
	}
}

func (m *mockLimiter) GetPerformanceMetrics() interface{} {
	return struct {
		HealthScore       float64
		PerformanceGrade  string
		RequestsPerSecond int64
	}{
		HealthScore:       95.5,
		PerformanceGrade:  "A",
		RequestsPerSecond: 1000,
	}
}

func TestHTTPRateLimiter_AllowedRequest(t *testing.T) {
	mockLim := &mockLimiter{
		allowFunc: func(ctx context.Context, key string) (limiter.Decision, error) {
			return limiter.Decision{
				Allowed:    true,
				Remaining:  50,
				RetryAfter: 0,
				Limit:      100,
				ResetAfter: 10 * time.Second,
			}, nil
		},
	}

	handler := HTTPRateLimiter(mockLim, func(r *http.Request) string {
		return r.RemoteAddr
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"

	rr := httptest.NewRecorder()
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	handler(nextHandler).ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, rr.Code)
	}

	// Check rate limit headers
	if rr.Header().Get("X-RateLimit-Limit") != "100" {
		t.Errorf("Expected X-RateLimit-Limit header to be 100, got %s", rr.Header().Get("X-RateLimit-Limit"))
	}

	if rr.Header().Get("X-RateLimit-Remaining") != "50" {
		t.Errorf("Expected X-RateLimit-Remaining header to be 50, got %s", rr.Header().Get("X-RateLimit-Remaining"))
	}

	if rr.Header().Get("X-RateLimit-Reset") != "10" {
		t.Errorf("Expected X-RateLimit-Reset header to be 10, got %s", rr.Header().Get("X-RateLimit-Reset"))
	}
}

func TestHTTPRateLimiter_DeniedRequest(t *testing.T) {
	mockLim := &mockLimiter{
		allowFunc: func(ctx context.Context, key string) (limiter.Decision, error) {
			return limiter.Decision{
				Allowed:    false,
				Remaining:  0,
				RetryAfter: 5 * time.Second,
				Limit:      100,
				ResetAfter: 10 * time.Second,
			}, nil
		},
	}

	handler := HTTPRateLimiter(mockLim, func(r *http.Request) string {
		return r.RemoteAddr
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"

	rr := httptest.NewRecorder()
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	handler(nextHandler).ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("Expected status %d, got %d", http.StatusTooManyRequests, rr.Code)
	}

	// Check rate limit headers
	if rr.Header().Get("X-RateLimit-Limit") != "100" {
		t.Errorf("Expected X-RateLimit-Limit header to be 100, got %s", rr.Header().Get("X-RateLimit-Limit"))
	}

	if rr.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Errorf("Expected X-RateLimit-Remaining header to be 0, got %s", rr.Header().Get("X-RateLimit-Remaining"))
	}

	if rr.Header().Get("Retry-After") != "5" {
		t.Errorf("Expected Retry-After header to be 5, got %s", rr.Header().Get("Retry-After"))
	}

	// Check response body
	expectedBody := `{"error": "Rate limit exceeded", "retry_after": "5s"}`
	if rr.Body.String() != expectedBody {
		t.Errorf("Expected response body %s, got %s", expectedBody, rr.Body.String())
	}
}

func TestHTTPRateLimiter_Error(t *testing.T) {
	mockLim := &mockLimiter{
		allowFunc: func(ctx context.Context, key string) (limiter.Decision, error) {
			return limiter.Decision{}, &mockError{}
		},
	}

	handler := HTTPRateLimiter(mockLim, func(r *http.Request) string {
		return r.RemoteAddr
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"

	rr := httptest.NewRecorder()
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	handler(nextHandler).ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("Expected status %d, got %d", http.StatusInternalServerError, rr.Code)
	}

	// Check response body
	expectedBody := `{"error": "Rate limiter error", "message": "mock error"}`
	if rr.Body.String() != expectedBody {
		t.Errorf("Expected response body %s, got %s", expectedBody, rr.Body.String())
	}
}

func TestHTTPRateLimiter_InvalidRequest(t *testing.T) {
	mockLim := &mockLimiter{}

	handler := HTTPRateLimiter(mockLim, func(r *http.Request) string {
		return r.RemoteAddr
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	req.Header.Set("User-Agent", string(make([]byte, 513))) // Too long

	rr := httptest.NewRecorder()
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	handler(nextHandler).ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestHTTPRateLimiter_InvalidKey(t *testing.T) {
	mockLim := &mockLimiter{}

	handler := HTTPRateLimiter(mockLim, func(r *http.Request) string {
		return "" // Invalid empty key
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"

	rr := httptest.NewRecorder()
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	handler(nextHandler).ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestHTTPRateLimiter_DefaultKeyFunc(t *testing.T) {
	mockLim := &mockLimiter{
		allowFunc: func(ctx context.Context, key string) (limiter.Decision, error) {
			if key != "192.168.1.1:12345" {
				t.Errorf("Expected key to be 192.168.1.1:12345, got %s", key)
			}
			return limiter.Decision{Allowed: true, Remaining: 50, Limit: 100}, nil
		},
	}

	handler := HTTPRateLimiter(mockLim, nil) // Use default key function

	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"

	rr := httptest.NewRecorder()
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	handler(nextHandler).ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, rr.Code)
	}
}

func TestMetricsHandler_AuthenticationDisabled(t *testing.T) {
	// Skip this test for now since we need the actual SkewAwareRedisLimiter type
	t.Skip("Skipping metrics handler test - requires actual limiter type")
}

// mockError is a simple error implementation for testing
type mockError struct{}

func (e *mockError) Error() string {
	return "mock error"
}
