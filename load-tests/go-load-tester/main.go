package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"
)

type LoadTestConfig struct {
	RateLimiterURL  string
	MonitoringToken string
	ConcurrentUsers int
	RequestsPerUser int
	TestDuration    time.Duration
	RequestInterval time.Duration
}

type TestResult struct {
	TotalRequests       int64
	SuccessfulRequests  int64
	FailedRequests      int64
	RateLimitedRequests int64
	AverageLatency      time.Duration
	MaxLatency          time.Duration
	MinLatency          time.Duration
	RequestsPerSecond   float64
	ErrorRate           float64
	CacheHitRate        float64
	CircuitBreakerTrips int64
}

type RateLimitRequest struct {
	Key    string `json:"key"`
	Tokens int64  `json:"tokens"`
}

type RateLimitResponse struct {
	Allowed    bool  `json:"allowed"`
	Remaining  int64 `json:"remaining"`
	Limit      int64 `json:"limit"`
	ResetAfter int64 `json:"reset_after"`
}

type MetricsResponse struct {
	Cache struct {
		HitRate float64 `json:"hit_rate"`
	} `json:"cache"`
	CircuitBreaker struct {
		State string `json:"state"`
	} `json:"circuit_breaker"`
	Performance struct {
		HealthScore float64 `json:"health_score"`
	} `json:"performance"`
}

func main() {
	config := LoadTestConfig{
		RateLimiterURL:  getEnv("RATE_LIMITER_URL", "http://rate-limiter:8080"),
		MonitoringToken: getEnv("MONITORING_TOKEN", "test-token"),
		ConcurrentUsers: getEnvInt("CONCURRENT_USERS", 1000),
		RequestsPerUser: getEnvInt("REQUESTS_PER_USER", 100),
		TestDuration:    getEnvDuration("TEST_DURATION", 5*time.Minute),
		RequestInterval: 100 * time.Millisecond,
	}

	fmt.Printf("Starting load test with configuration:\n")
	fmt.Printf("  Rate Limiter URL: %s\n", config.RateLimiterURL)
	fmt.Printf("  Concurrent Users: %d\n", config.ConcurrentUsers)
	fmt.Printf("  Requests per User: %d\n", config.RequestsPerUser)
	fmt.Printf("  Test Duration: %v\n", config.TestDuration)
	fmt.Printf("  Request Interval: %v\n", config.RequestInterval)

	result := runLoadTest(config)
	printResults(result)
	saveResults(result)
}

func runLoadTest(config LoadTestConfig) TestResult {
	var wg sync.WaitGroup
	var mu sync.Mutex

	result := TestResult{
		MinLatency: time.Hour, // Initialize with high value
	}

	startTime := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), config.TestDuration)
	defer cancel()

	// Start workers
	for i := 0; i < config.ConcurrentUsers; i++ {
		wg.Add(1)
		go func(userID int) {
			defer wg.Done()
			userWorker(ctx, config, userID, &result, &mu)
		}(i)
	}

	// Wait for all workers to complete or timeout
	wg.Wait()

	// Calculate final metrics
	duration := time.Since(startTime)
	result.RequestsPerSecond = float64(result.TotalRequests) / duration.Seconds()

	if result.TotalRequests > 0 {
		result.ErrorRate = float64(result.FailedRequests) / float64(result.TotalRequests) * 100
	}

	return result
}

func userWorker(ctx context.Context, config LoadTestConfig, userID int, result *TestResult, mu *sync.Mutex) {
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	requestCount := 0

	for {
		select {
		case <-ctx.Done():
			return
		default:
			// Make request
			latency, success, rateLimited := makeRequest(client, config, userID, requestCount)

			// Update metrics
			mu.Lock()
			result.TotalRequests++
			if success {
				result.SuccessfulRequests++
			} else if rateLimited {
				result.RateLimitedRequests++
			} else {
				result.FailedRequests++
			}

			if latency > 0 {
				if latency < result.MinLatency {
					result.MinLatency = latency
				}
				if latency > result.MaxLatency {
					result.MaxLatency = latency
				}
				// Update average latency
				totalLatency := result.AverageLatency * time.Duration(result.TotalRequests-1)
				result.AverageLatency = (totalLatency + latency) / time.Duration(result.TotalRequests)
			}
			mu.Unlock()

			requestCount++

			// Check if user has completed their quota
			if requestCount >= config.RequestsPerUser {
				return
			}

			// Wait before next request
			select {
			case <-time.After(config.RequestInterval):
			case <-ctx.Done():
				return
			}
		}
	}
}

func makeRequest(client *http.Client, config LoadTestConfig, userID, requestCount int) (time.Duration, bool, bool) {
	start := time.Now()

	// Create rate limit request
	reqBody := RateLimitRequest{
		Key:    fmt.Sprintf("user-%d-%d", userID, requestCount),
		Tokens: 1,
	}

	jsonBody, _ := json.Marshal(reqBody)

	req, err := http.NewRequest("POST", config.RateLimiterURL+"/api/rate-limit", bytes.NewBuffer(jsonBody))
	if err != nil {
		return time.Since(start), false, false
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", fmt.Sprintf("go-load-tester-%d", userID))
	req.Header.Set("X-Forwarded-For", fmt.Sprintf("192.168.1.%d", userID%254+1))

	resp, err := client.Do(req)
	latency := time.Since(start)

	if err != nil {
		return latency, false, false
	}
	defer resp.Body.Close()

	// Read response body
	body, _ := io.ReadAll(resp.Body)

	// Check if rate limited
	rateLimited := resp.StatusCode == 429

	// Check if successful
	success := resp.StatusCode == 200 || rateLimited

	// Try to parse metrics if it's a successful request
	if success && resp.StatusCode == 200 {
		var rateLimitResp RateLimitResponse
		if json.Unmarshal(body, &rateLimitResp) == nil {
			// Log successful rate limit check
		}
	}

	return latency, success, rateLimited
}

func printResults(result TestResult) {
	fmt.Printf("\n=== LOAD TEST RESULTS ===\n")
	fmt.Printf("Total Requests: %d\n", result.TotalRequests)
	fmt.Printf("Successful Requests: %d\n", result.SuccessfulRequests)
	fmt.Printf("Failed Requests: %d\n", result.FailedRequests)
	fmt.Printf("Rate Limited Requests: %d\n", result.RateLimitedRequests)
	fmt.Printf("Requests per Second: %.2f\n", result.RequestsPerSecond)
	fmt.Printf("Error Rate: %.2f%%\n", result.ErrorRate)
	fmt.Printf("Average Latency: %v\n", result.AverageLatency)
	fmt.Printf("Min Latency: %v\n", result.MinLatency)
	fmt.Printf("Max Latency: %v\n", result.MaxLatency)
	fmt.Printf("Cache Hit Rate: %.2f%%\n", result.CacheHitRate)
	fmt.Printf("Circuit Breaker Trips: %d\n", result.CircuitBreakerTrips)

	// Performance assessment
	fmt.Printf("\n=== PERFORMANCE ASSESSMENT ===\n")
	if result.ErrorRate < 1.0 {
		fmt.Printf("✅ Error Rate: EXCELLENT (%.2f%% < 1%%)\n", result.ErrorRate)
	} else if result.ErrorRate < 5.0 {
		fmt.Printf("⚠️  Error Rate: ACCEPTABLE (%.2f%% < 5%%)\n", result.ErrorRate)
	} else {
		fmt.Printf("❌ Error Rate: POOR (%.2f%% > 5%%)\n", result.ErrorRate)
	}

	if result.AverageLatency < 50*time.Millisecond {
		fmt.Printf("✅ Latency: EXCELLENT (%.2fms < 50ms)\n", float64(result.AverageLatency.Nanoseconds())/1e6)
	} else if result.AverageLatency < 100*time.Millisecond {
		fmt.Printf("⚠️  Latency: ACCEPTABLE (%.2fms < 100ms)\n", float64(result.AverageLatency.Nanoseconds())/1e6)
	} else {
		fmt.Printf("❌ Latency: POOR (%.2fms > 100ms)\n", float64(result.AverageLatency.Nanoseconds())/1e6)
	}

	if result.RequestsPerSecond > 1000 {
		fmt.Printf("✅ Throughput: EXCELLENT (%.0f RPS > 1000)\n", result.RequestsPerSecond)
	} else if result.RequestsPerSecond > 500 {
		fmt.Printf("⚠️  Throughput: ACCEPTABLE (%.0f RPS > 500)\n", result.RequestsPerSecond)
	} else {
		fmt.Printf("❌ Throughput: POOR (%.0f RPS < 500)\n", result.RequestsPerSecond)
	}
}

func saveResults(result TestResult) {
	// Save results to JSON file
	jsonData, _ := json.MarshalIndent(result, "", "  ")
	err := os.WriteFile("/results/go-load-test-results.json", jsonData, 0644)
	if err != nil {
		log.Printf("Failed to save JSON results: %v", err)
	}

	// Save results to text file
	textData := fmt.Sprintf(`
Load Test Results
================
Total Requests: %d
Successful Requests: %d
Failed Requests: %d
Rate Limited Requests: %d
Requests per Second: %.2f
Error Rate: %.2f%%
Average Latency: %v
Min Latency: %v
Max Latency: %v
Cache Hit Rate: %.2f%%
Circuit Breaker Trips: %d

System Info
===========
Go Version: %s
OS: %s
Architecture: %s
CPU Cores: %d
`, result.TotalRequests, result.SuccessfulRequests, result.FailedRequests,
		result.RateLimitedRequests, result.RequestsPerSecond, result.ErrorRate,
		result.AverageLatency, result.MinLatency, result.MaxLatency,
		result.CacheHitRate, result.CircuitBreakerTrips,
		runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU())

	err = os.WriteFile("/results/go-load-test-results.txt", []byte(textData), 0644)
	if err != nil {
		log.Printf("Failed to save text results: %v", err)
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var result int
		if _, err := fmt.Sscanf(value, "%d", &result); err == nil {
			return result
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}
