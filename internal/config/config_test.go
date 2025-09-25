package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadConfig(t *testing.T) {
	// Set environment variables for testing
	os.Setenv("REDIS_ADDR", "test-redis:6379")
	os.Setenv("REDIS_PASSWORD", "test-password")
	os.Setenv("RATE_LIMIT", "200")
	os.Setenv("REFILL_RATE", "75.0")
	os.Setenv("METRICS_AUTH_TOKEN", "test-token")

	defer func() {
		os.Unsetenv("REDIS_ADDR")
		os.Unsetenv("REDIS_PASSWORD")
		os.Unsetenv("RATE_LIMIT")
		os.Unsetenv("REFILL_RATE")
		os.Unsetenv("METRICS_AUTH_TOKEN")
	}()

	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if config.Redis.Addr != "test-redis:6379" {
		t.Errorf("Redis.Addr = %s, want test-redis:6379", config.Redis.Addr)
	}

	if config.Redis.Password != "test-password" {
		t.Errorf("Redis.Password = %s, want test-password", config.Redis.Password)
	}

	if config.RateLimit.Limit != 200 {
		t.Errorf("RateLimit.Limit = %d, want 200", config.RateLimit.Limit)
	}

	if config.RateLimit.RefillRate != 75.0 {
		t.Errorf("RateLimit.RefillRate = %f, want 75.0", config.RateLimit.RefillRate)
	}

	if config.Monitoring.AuthToken != "test-token" {
		t.Errorf("Monitoring.AuthToken = %s, want test-token", config.Monitoring.AuthToken)
	}
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{
			name: "valid configuration",
			config: Config{
				Redis: RedisConfig{
					Addr:     "localhost:6379",
					Password: "password",
				},
				RateLimit: RateLimitConfig{
					Limit:      100,
					RefillRate: 50.0,
					Burst:      150,
				},
				Monitoring: MonitoringConfig{
					EnableMetrics: true,
					AuthToken:     "token",
				},
			},
			wantErr: false,
		},
		{
			name: "missing Redis address",
			config: Config{
				Redis: RedisConfig{
					Addr: "",
				},
			},
			wantErr: true,
		},
		{
			name: "invalid rate limit",
			config: Config{
				Redis: RedisConfig{
					Addr: "localhost:6379",
				},
				RateLimit: RateLimitConfig{
					Limit: 0,
				},
			},
			wantErr: true,
		},
		{
			name: "invalid refill rate",
			config: Config{
				Redis: RedisConfig{
					Addr: "localhost:6379",
				},
				RateLimit: RateLimitConfig{
					Limit:      100,
					RefillRate: 0,
				},
			},
			wantErr: true,
		},
		{
			name: "invalid burst",
			config: Config{
				Redis: RedisConfig{
					Addr: "localhost:6379",
				},
				RateLimit: RateLimitConfig{
					Limit:      100,
					RefillRate: 50.0,
					Burst:      0,
				},
			},
			wantErr: true,
		},
		{
			name: "missing metrics token when enabled",
			config: Config{
				Redis: RedisConfig{
					Addr: "localhost:6379",
				},
				RateLimit: RateLimitConfig{
					Limit:      100,
					RefillRate: 50.0,
					Burst:      150,
				},
				Monitoring: MonitoringConfig{
					EnableMetrics: true,
					AuthToken:     "",
				},
			},
			wantErr: true,
		},
		{
			name: "missing metrics token when disabled",
			config: Config{
				Redis: RedisConfig{
					Addr: "localhost:6379",
				},
				RateLimit: RateLimitConfig{
					Limit:      100,
					RefillRate: 50.0,
					Burst:      150,
				},
				Monitoring: MonitoringConfig{
					EnableMetrics: false,
					AuthToken:     "",
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Config.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestConfig_NewRedisClient(t *testing.T) {
	config := &Config{
		Redis: RedisConfig{
			Addr:     "localhost:6379",
			Password: "test-password",
			DB:       1,
			TLS:      false,
		},
	}

	client, err := config.NewRedisClient()
	if err != nil {
		t.Fatalf("NewRedisClient() error = %v", err)
	}

	if client == nil {
		t.Error("NewRedisClient() returned nil client")
	}
}

func TestConfig_NewRedisClientWithTLS(t *testing.T) {
	config := &Config{
		Redis: RedisConfig{
			Addr:          "localhost:6379",
			Password:      "test-password",
			DB:            1,
			TLS:           true,
			TLSSkipVerify: true,
		},
	}

	client, err := config.NewRedisClient()
	if err != nil {
		t.Fatalf("NewRedisClient() error = %v", err)
	}

	if client == nil {
		t.Error("NewRedisClient() returned nil client")
	}
}

func TestLoadServerConfig(t *testing.T) {
	os.Setenv("ADDR", ":9090")
	os.Setenv("READ_TIMEOUT", "15s")
	os.Setenv("WRITE_TIMEOUT", "20s")
	os.Setenv("IDLE_TIMEOUT", "120s")

	defer func() {
		os.Unsetenv("ADDR")
		os.Unsetenv("READ_TIMEOUT")
		os.Unsetenv("WRITE_TIMEOUT")
		os.Unsetenv("IDLE_TIMEOUT")
	}()

	config := loadServerConfig()

	if config.Addr != ":9090" {
		t.Errorf("Addr = %s, want :9090", config.Addr)
	}

	if config.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %v, want %v", config.ReadTimeout, 15*time.Second)
	}

	if config.WriteTimeout != 20*time.Second {
		t.Errorf("WriteTimeout = %v, want %v", config.WriteTimeout, 20*time.Second)
	}

	if config.IdleTimeout != 120*time.Second {
		t.Errorf("IdleTimeout = %v, want %v", config.IdleTimeout, 120*time.Second)
	}
}

func TestLoadRedisConfig(t *testing.T) {
	os.Setenv("REDIS_ADDR", "test-redis:6380")
	os.Setenv("REDIS_PASSWORD", "test-pass")
	os.Setenv("REDIS_DB", "2")
	os.Setenv("REDIS_MAX_RETRIES", "5")
	os.Setenv("REDIS_POOL_SIZE", "20")
	os.Setenv("REDIS_TLS", "true")

	defer func() {
		os.Unsetenv("REDIS_ADDR")
		os.Unsetenv("REDIS_PASSWORD")
		os.Unsetenv("REDIS_DB")
		os.Unsetenv("REDIS_MAX_RETRIES")
		os.Unsetenv("REDIS_POOL_SIZE")
		os.Unsetenv("REDIS_TLS")
	}()

	config := loadRedisConfig()

	if config.Addr != "test-redis:6380" {
		t.Errorf("Addr = %s, want test-redis:6380", config.Addr)
	}

	if config.Password != "test-pass" {
		t.Errorf("Password = %s, want test-pass", config.Password)
	}

	if config.DB != 2 {
		t.Errorf("DB = %d, want 2", config.DB)
	}

	if config.MaxRetries != 5 {
		t.Errorf("MaxRetries = %d, want 5", config.MaxRetries)
	}

	if config.PoolSize != 20 {
		t.Errorf("PoolSize = %d, want 20", config.PoolSize)
	}

	if !config.TLS {
		t.Errorf("TLS = %v, want true", config.TLS)
	}
}

func TestLoadRateLimitConfig(t *testing.T) {
	os.Setenv("RATE_LIMIT", "300")
	os.Setenv("REFILL_RATE", "100.5")
	os.Setenv("BURST_LIMIT", "400")
	os.Setenv("RATE_LIMIT_PREFIX", "test:")
	os.Setenv("MAX_SKEW_THRESHOLD", "200ms")
	os.Setenv("SKEW_DETECTION_WINDOW", "45s")
	os.Setenv("ENABLE_SKEW_DETECTION", "false")
	os.Setenv("CONSERVATIVE_MODE", "false")
	os.Setenv("SLIDING_WINDOW", "true")
	os.Setenv("WINDOW_SIZE", "120s")

	defer func() {
		os.Unsetenv("RATE_LIMIT")
		os.Unsetenv("REFILL_RATE")
		os.Unsetenv("BURST_LIMIT")
		os.Unsetenv("RATE_LIMIT_PREFIX")
		os.Unsetenv("MAX_SKEW_THRESHOLD")
		os.Unsetenv("SKEW_DETECTION_WINDOW")
		os.Unsetenv("ENABLE_SKEW_DETECTION")
		os.Unsetenv("CONSERVATIVE_MODE")
		os.Unsetenv("SLIDING_WINDOW")
		os.Unsetenv("WINDOW_SIZE")
	}()

	config := loadRateLimitConfig()

	if config.Limit != 300 {
		t.Errorf("Limit = %d, want 300", config.Limit)
	}

	if config.RefillRate != 100.5 {
		t.Errorf("RefillRate = %f, want 100.5", config.RefillRate)
	}

	if config.Burst != 400 {
		t.Errorf("Burst = %d, want 400", config.Burst)
	}

	if config.Prefix != "test:" {
		t.Errorf("Prefix = %s, want test:", config.Prefix)
	}

	if config.MaxSkewThreshold != 200*time.Millisecond {
		t.Errorf("MaxSkewThreshold = %v, want %v", config.MaxSkewThreshold, 200*time.Millisecond)
	}

	if config.SkewDetectionWindow != 45*time.Second {
		t.Errorf("SkewDetectionWindow = %v, want %v", config.SkewDetectionWindow, 45*time.Second)
	}

	if config.EnableSkewDetection {
		t.Errorf("EnableSkewDetection = %v, want false", config.EnableSkewDetection)
	}

	if config.ConservativeMode {
		t.Errorf("ConservativeMode = %v, want false", config.ConservativeMode)
	}

	if !config.SlidingWindow {
		t.Errorf("SlidingWindow = %v, want true", config.SlidingWindow)
	}

	if config.WindowSize != 120*time.Second {
		t.Errorf("WindowSize = %v, want %v", config.WindowSize, 120*time.Second)
	}
}

func TestLoadMonitoringConfig(t *testing.T) {
	os.Setenv("ENABLE_METRICS", "false")
	os.Setenv("METRICS_PORT", "9091")
	os.Setenv("METRICS_AUTH_TOKEN", "monitoring-token")
	os.Setenv("LOG_LEVEL", "debug")

	defer func() {
		os.Unsetenv("ENABLE_METRICS")
		os.Unsetenv("METRICS_PORT")
		os.Unsetenv("METRICS_AUTH_TOKEN")
		os.Unsetenv("LOG_LEVEL")
	}()

	config := loadMonitoringConfig()

	if config.EnableMetrics {
		t.Errorf("EnableMetrics = %v, want false", config.EnableMetrics)
	}

	if config.MetricsPort != "9091" {
		t.Errorf("MetricsPort = %s, want 9091", config.MetricsPort)
	}

	if config.AuthToken != "monitoring-token" {
		t.Errorf("AuthToken = %s, want monitoring-token", config.AuthToken)
	}

	if config.LogLevel != "debug" {
		t.Errorf("LogLevel = %s, want debug", config.LogLevel)
	}
}

func TestLoadSecurityConfig(t *testing.T) {
	os.Setenv("ENABLE_TLS", "true")
	os.Setenv("TLS_CERT_FILE", "/path/to/cert.pem")
	os.Setenv("TLS_KEY_FILE", "/path/to/key.pem")
	os.Setenv("ALLOWED_ORIGINS", "https://example.com")
	os.Setenv("MAX_REQUEST_SIZE", "2097152")

	defer func() {
		os.Unsetenv("ENABLE_TLS")
		os.Unsetenv("TLS_CERT_FILE")
		os.Unsetenv("TLS_KEY_FILE")
		os.Unsetenv("ALLOWED_ORIGINS")
		os.Unsetenv("MAX_REQUEST_SIZE")
	}()

	config := loadSecurityConfig()

	if !config.EnableTLS {
		t.Errorf("EnableTLS = %v, want true", config.EnableTLS)
	}

	if config.TLSCertFile != "/path/to/cert.pem" {
		t.Errorf("TLSCertFile = %s, want /path/to/cert.pem", config.TLSCertFile)
	}

	if config.TLSKeyFile != "/path/to/key.pem" {
		t.Errorf("TLSKeyFile = %s, want /path/to/key.pem", config.TLSKeyFile)
	}

	if config.AllowedOrigins != "https://example.com" {
		t.Errorf("AllowedOrigins = %s, want https://example.com", config.AllowedOrigins)
	}

	if config.MaxRequestSize != 2097152 {
		t.Errorf("MaxRequestSize = %d, want 2097152", config.MaxRequestSize)
	}
}

func TestParseDuration(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
	}{
		{"1s", 1 * time.Second},
		{"100ms", 100 * time.Millisecond},
		{"5m", 5 * time.Minute},
		{"1h", 1 * time.Hour},
		{"invalid", 0},
		{"", 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseDuration(tt.input)
			if result != tt.expected {
				t.Errorf("parseDuration(%s) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseInt(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"123", 123},
		{"0", 0},
		{"-1", -1},
		{"invalid", 0},
		{"", 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseInt(tt.input)
			if result != tt.expected {
				t.Errorf("parseInt(%s) = %d, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseInt64(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
	}{
		{"123", 123},
		{"0", 0},
		{"-1", -1},
		{"9223372036854775807", 9223372036854775807},
		{"invalid", 0},
		{"", 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseInt64(tt.input)
			if result != tt.expected {
				t.Errorf("parseInt64(%s) = %d, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseFloat64(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
	}{
		{"123.45", 123.45},
		{"0", 0.0},
		{"-1.5", -1.5},
		{"invalid", 0.0},
		{"", 0.0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseFloat64(tt.input)
			if result != tt.expected {
				t.Errorf("parseFloat64(%s) = %f, want %f", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseBool(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"true", true},
		{"false", false},
		{"TRUE", true},
		{"FALSE", false},
		{"1", true},
		{"0", false},
		{"invalid", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseBool(tt.input)
			if result != tt.expected {
				t.Errorf("parseBool(%s) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGetEnv(t *testing.T) {
	os.Setenv("TEST_VAR", "test-value")

	defer os.Unsetenv("TEST_VAR")

	tests := []struct {
		key          string
		defaultValue string
		expected     string
	}{
		{"TEST_VAR", "default", "test-value"},
		{"NON_EXISTENT", "default", "default"},
		{"", "default", "default"},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			result := getEnv(tt.key, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("getEnv(%s, %s) = %s, want %s", tt.key, tt.defaultValue, result, tt.expected)
			}
		})
	}
}
