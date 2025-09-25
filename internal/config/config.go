package config

import (
	"crypto/tls"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Config holds all configuration for the rate limiter.
type Config struct {
	Server     ServerConfig     `json:"server"`
	Redis      RedisConfig      `json:"redis"`
	RateLimit  RateLimitConfig  `json:"rate_limit"`
	Monitoring MonitoringConfig `json:"monitoring"`
	Security   SecurityConfig   `json:"security"`
}

// ServerConfig holds HTTP server configuration.
type ServerConfig struct {
	Addr         string        `env:"ADDR" default:":8080"`
	ReadTimeout  time.Duration `env:"READ_TIMEOUT" default:"10s"`
	WriteTimeout time.Duration `env:"WRITE_TIMEOUT" default:"10s"`
	IdleTimeout  time.Duration `env:"IDLE_TIMEOUT" default:"60s"`
}

// RedisConfig holds Redis connection configuration.
type RedisConfig struct {
	Addr         string `env:"REDIS_ADDR" default:"localhost:6379"`
	Password     string `env:"REDIS_PASSWORD"`
	DB           int    `env:"REDIS_DB" default:"0"`
	MaxRetries   int    `env:"REDIS_MAX_RETRIES" default:"3"`
	PoolSize     int    `env:"REDIS_POOL_SIZE" default:"10"`
	MinIdleConns int    `env:"REDIS_MIN_IDLE_CONNS" default:"5"`

	// TLS Configuration
	TLS           bool   `env:"REDIS_TLS" default:"false"`
	TLSSkipVerify bool   `env:"REDIS_TLS_SKIP_VERIFY" default:"false"`
	TLSCertFile   string `env:"REDIS_TLS_CERT_FILE"`
	TLSKeyFile    string `env:"REDIS_TLS_KEY_FILE"`
	TLSRootCA     string `env:"REDIS_TLS_ROOT_CA"`
}

// RateLimitConfig holds rate limiting configuration.
type RateLimitConfig struct {
	Limit               int64         `env:"RATE_LIMIT" default:"100"`
	RefillRate          float64       `env:"REFILL_RATE" default:"50.0"`
	Burst               int64         `env:"BURST_LIMIT" default:"150"`
	Prefix              string        `env:"RATE_LIMIT_PREFIX" default:"rl:prod:"`
	MaxSkewThreshold    time.Duration `env:"MAX_SKEW_THRESHOLD" default:"100ms"`
	SkewDetectionWindow time.Duration `env:"SKEW_DETECTION_WINDOW" default:"30s"`
	EnableSkewDetection bool          `env:"ENABLE_SKEW_DETECTION" default:"true"`
	ConservativeMode    bool          `env:"CONSERVATIVE_MODE" default:"true"`
	SlidingWindow       bool          `env:"SLIDING_WINDOW" default:"false"`
	WindowSize          time.Duration `env:"WINDOW_SIZE" default:"60s"`
}

// MonitoringConfig holds monitoring configuration.
type MonitoringConfig struct {
	EnableMetrics bool   `env:"ENABLE_METRICS" default:"true"`
	MetricsPort   string `env:"METRICS_PORT" default:"8081"`
	AuthToken     string `env:"METRICS_AUTH_TOKEN"`
	LogLevel      string `env:"LOG_LEVEL" default:"info"`
}

// SecurityConfig holds security configuration.
type SecurityConfig struct {
	EnableTLS      bool   `env:"ENABLE_TLS" default:"false"`
	TLSCertFile    string `env:"TLS_CERT_FILE"`
	TLSKeyFile     string `env:"TLS_KEY_FILE"`
	AllowedOrigins string `env:"ALLOWED_ORIGINS" default:"*"`
	MaxRequestSize int64  `env:"MAX_REQUEST_SIZE" default:"1048576"` // 1MB
}

// LoadConfig loads configuration from environment variables.
func LoadConfig() (*Config, error) {
	config := &Config{
		Server:     loadServerConfig(),
		Redis:      loadRedisConfig(),
		RateLimit:  loadRateLimitConfig(),
		Monitoring: loadMonitoringConfig(),
		Security:   loadSecurityConfig(),
	}

	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return config, nil
}

// Validate validates the configuration.
func (c *Config) Validate() error {
	// Validate Redis configuration
	if c.Redis.Addr == "" {
		return fmt.Errorf("redis address is required")
	}

	if c.Redis.TLS && c.Redis.TLSSkipVerify {
		// Log warning but don't fail
		fmt.Printf("WARNING: Redis TLS verification is disabled\n")
	}

	// Validate rate limit configuration
	if c.RateLimit.Limit <= 0 {
		return fmt.Errorf("rate limit must be positive")
	}

	if c.RateLimit.RefillRate <= 0 {
		return fmt.Errorf("refill rate must be positive")
	}

	if c.RateLimit.Burst <= 0 {
		return fmt.Errorf("burst limit must be positive")
	}

	// Validate monitoring configuration
	if c.Monitoring.EnableMetrics && c.Monitoring.AuthToken == "" {
		return fmt.Errorf("metrics auth token is required when metrics are enabled")
	}

	return nil
}

// NewRedisClient creates a new Redis client with the given configuration.
func (c *Config) NewRedisClient() (*redis.Client, error) {
	options := &redis.Options{
		Addr:         c.Redis.Addr,
		Password:     c.Redis.Password,
		DB:           c.Redis.DB,
		MaxRetries:   c.Redis.MaxRetries,
		PoolSize:     c.Redis.PoolSize,
		MinIdleConns: c.Redis.MinIdleConns,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	}

	// Configure TLS if enabled
	if c.Redis.TLS {
		tlsConfig := &tls.Config{
			InsecureSkipVerify: c.Redis.TLSSkipVerify,
		}

		// Load custom certificates if provided
		if c.Redis.TLSCertFile != "" && c.Redis.TLSKeyFile != "" {
			cert, err := tls.LoadX509KeyPair(c.Redis.TLSCertFile, c.Redis.TLSKeyFile)
			if err != nil {
				return nil, fmt.Errorf("failed to load TLS certificate: %w", err)
			}
			tlsConfig.Certificates = []tls.Certificate{cert}
		}

		// Load root CA if provided
		if c.Redis.TLSRootCA != "" {
			// Implementation would load root CA here
			// For now, we'll use the default system roots
		}

		options.TLSConfig = tlsConfig
	}

	return redis.NewClient(options), nil
}

// loadServerConfig loads server configuration from environment variables.
func loadServerConfig() ServerConfig {
	return ServerConfig{
		Addr:         getEnv("ADDR", ":8080"),
		ReadTimeout:  parseDuration(getEnv("READ_TIMEOUT", "10s")),
		WriteTimeout: parseDuration(getEnv("WRITE_TIMEOUT", "10s")),
		IdleTimeout:  parseDuration(getEnv("IDLE_TIMEOUT", "60s")),
	}
}

// loadRedisConfig loads Redis configuration from environment variables.
func loadRedisConfig() RedisConfig {
	return RedisConfig{
		Addr:          getEnv("REDIS_ADDR", "localhost:6379"),
		Password:      getEnv("REDIS_PASSWORD", ""),
		DB:            parseInt(getEnv("REDIS_DB", "0")),
		MaxRetries:    parseInt(getEnv("REDIS_MAX_RETRIES", "3")),
		PoolSize:      parseInt(getEnv("REDIS_POOL_SIZE", "10")),
		MinIdleConns:  parseInt(getEnv("REDIS_MIN_IDLE_CONNS", "5")),
		TLS:           parseBool(getEnv("REDIS_TLS", "false")),
		TLSSkipVerify: parseBool(getEnv("REDIS_TLS_SKIP_VERIFY", "false")),
		TLSCertFile:   getEnv("REDIS_TLS_CERT_FILE", ""),
		TLSKeyFile:    getEnv("REDIS_TLS_KEY_FILE", ""),
		TLSRootCA:     getEnv("REDIS_TLS_ROOT_CA", ""),
	}
}

// loadRateLimitConfig loads rate limit configuration from environment variables.
func loadRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		Limit:               parseInt64(getEnv("RATE_LIMIT", "100")),
		RefillRate:          parseFloat64(getEnv("REFILL_RATE", "50.0")),
		Burst:               parseInt64(getEnv("BURST_LIMIT", "150")),
		Prefix:              getEnv("RATE_LIMIT_PREFIX", "rl:prod:"),
		MaxSkewThreshold:    parseDuration(getEnv("MAX_SKEW_THRESHOLD", "100ms")),
		SkewDetectionWindow: parseDuration(getEnv("SKEW_DETECTION_WINDOW", "30s")),
		EnableSkewDetection: parseBool(getEnv("ENABLE_SKEW_DETECTION", "true")),
		ConservativeMode:    parseBool(getEnv("CONSERVATIVE_MODE", "true")),
		SlidingWindow:       parseBool(getEnv("SLIDING_WINDOW", "false")),
		WindowSize:          parseDuration(getEnv("WINDOW_SIZE", "60s")),
	}
}

// loadMonitoringConfig loads monitoring configuration from environment variables.
func loadMonitoringConfig() MonitoringConfig {
	return MonitoringConfig{
		EnableMetrics: parseBool(getEnv("ENABLE_METRICS", "true")),
		MetricsPort:   getEnv("METRICS_PORT", "8081"),
		AuthToken:     getEnv("METRICS_AUTH_TOKEN", ""),
		LogLevel:      getEnv("LOG_LEVEL", "info"),
	}
}

// loadSecurityConfig loads security configuration from environment variables.
func loadSecurityConfig() SecurityConfig {
	return SecurityConfig{
		EnableTLS:      parseBool(getEnv("ENABLE_TLS", "false")),
		TLSCertFile:    getEnv("TLS_CERT_FILE", ""),
		TLSKeyFile:     getEnv("TLS_KEY_FILE", ""),
		AllowedOrigins: getEnv("ALLOWED_ORIGINS", "*"),
		MaxRequestSize: parseInt64(getEnv("MAX_REQUEST_SIZE", "1048576")),
	}
}

// Helper functions for parsing environment variables
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parseInt(s string) int {
	if i, err := strconv.Atoi(s); err == nil {
		return i
	}
	return 0
}

func parseInt64(s string) int64 {
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return i
	}
	return 0
}

func parseFloat64(s string) float64 {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return 0.0
}

func parseBool(s string) bool {
	if b, err := strconv.ParseBool(s); err == nil {
		return b
	}
	return false
}

func parseDuration(s string) time.Duration {
	if d, err := time.ParseDuration(s); err == nil {
		return d
	}
	return 0
}
