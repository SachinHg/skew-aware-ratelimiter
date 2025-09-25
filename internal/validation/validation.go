package validation

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ValidationError represents a validation error.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("validation error in field %s: %s", e.Field, e.Message)
}

// Validator provides validation functions for rate limiter inputs.
type Validator struct {
	maxKeyLength      int
	maxTokenCount     int64
	allowedKeyPattern *regexp.Regexp
}

// NewValidator creates a new validator with default settings.
func NewValidator() *Validator {
	return &Validator{
		maxKeyLength:      250,  // Redis key length limit
		maxTokenCount:     1000, // Reasonable upper limit
		allowedKeyPattern: regexp.MustCompile(`^[a-zA-Z0-9:_\-\.]+$`),
	}
}

// ValidateKey validates a rate limiting key.
func (v *Validator) ValidateKey(key string) error {
	if key == "" {
		return ValidationError{Field: "key", Message: "cannot be empty"}
	}

	if len(key) > v.maxKeyLength {
		return ValidationError{
			Field:   "key",
			Message: fmt.Sprintf("too long (max %d characters)", v.maxKeyLength),
		}
	}

	if !utf8.ValidString(key) {
		return ValidationError{Field: "key", Message: "contains invalid UTF-8"}
	}

	if !v.allowedKeyPattern.MatchString(key) {
		return ValidationError{
			Field:   "key",
			Message: "contains invalid characters (only alphanumeric, colon, underscore, hyphen, and dot allowed)",
		}
	}

	return nil
}

// ValidateTokenCount validates the number of tokens to consume.
func (v *Validator) ValidateTokenCount(n int64) error {
	if n <= 0 {
		return ValidationError{Field: "tokenCount", Message: "must be positive"}
	}

	if n > v.maxTokenCount {
		return ValidationError{
			Field:   "tokenCount",
			Message: fmt.Sprintf("exceeds maximum (%d)", v.maxTokenCount),
		}
	}

	return nil
}

// ValidateIPAddress validates an IP address.
func (v *Validator) ValidateIPAddress(ip string) error {
	if ip == "" {
		return ValidationError{Field: "ip", Message: "cannot be empty"}
	}

	if net.ParseIP(ip) == nil {
		return ValidationError{Field: "ip", Message: "invalid IP address format"}
	}

	return nil
}

// ValidateAPIKey validates an API key format.
func (v *Validator) ValidateAPIKey(apiKey string) error {
	if apiKey == "" {
		return ValidationError{Field: "apiKey", Message: "cannot be empty"}
	}

	if len(apiKey) < 8 {
		return ValidationError{Field: "apiKey", Message: "too short (minimum 8 characters)"}
	}

	if len(apiKey) > 128 {
		return ValidationError{Field: "apiKey", Message: "too long (maximum 128 characters)"}
	}

	// Check for basic security patterns
	if strings.Contains(strings.ToLower(apiKey), "password") {
		return ValidationError{Field: "apiKey", Message: "contains sensitive information"}
	}

	return nil
}

// ValidateRequest validates an HTTP request for rate limiting.
func (v *Validator) ValidateRequest(r *http.Request) error {
	// Check request size
	if r.ContentLength > 10*1024*1024 { // 10MB limit
		return ValidationError{Field: "request", Message: "too large"}
	}

	// Validate User-Agent header
	userAgent := r.Header.Get("User-Agent")
	if userAgent != "" && len(userAgent) > 512 {
		return ValidationError{Field: "userAgent", Message: "too long"}
	}

	// Validate X-Forwarded-For header
	xForwardedFor := r.Header.Get("X-Forwarded-For")
	if xForwardedFor != "" {
		ips := strings.Split(xForwardedFor, ",")
		if len(ips) > 10 { // Reasonable limit for proxy chains
			return ValidationError{Field: "xForwardedFor", Message: "too many IP addresses"}
		}

		for _, ip := range ips {
			ip = strings.TrimSpace(ip)
			if err := v.ValidateIPAddress(ip); err != nil {
				return err
			}
		}
	}

	return nil
}

// SanitizeKey sanitizes a rate limiting key to prevent injection attacks.
func (v *Validator) SanitizeKey(key string) string {
	// Remove any null bytes
	key = strings.ReplaceAll(key, "\x00", "")

	// Truncate if too long
	if len(key) > v.maxKeyLength {
		key = key[:v.maxKeyLength]
	}

	// Replace invalid characters with underscores
	key = v.allowedKeyPattern.ReplaceAllStringFunc(key, func(s string) string {
		if v.allowedKeyPattern.MatchString(s) {
			return s
		}
		return "_"
	})

	return key
}

// ValidateRateLimitConfig validates rate limiting configuration.
func (v *Validator) ValidateRateLimitConfig(limit, burst int64, refillRate float64) error {
	if limit <= 0 {
		return ValidationError{Field: "limit", Message: "must be positive"}
	}

	if limit > 1000000 { // 1M requests per window seems excessive
		return ValidationError{Field: "limit", Message: "too high (max 1,000,000)"}
	}

	if burst <= 0 {
		return ValidationError{Field: "burst", Message: "must be positive"}
	}

	if burst > limit*10 { // Burst shouldn't be more than 10x the limit
		return ValidationError{Field: "burst", Message: "too high relative to limit"}
	}

	if refillRate <= 0 {
		return ValidationError{Field: "refillRate", Message: "must be positive"}
	}

	if refillRate > float64(limit)*100 { // Refill rate shouldn't be excessive
		return ValidationError{Field: "refillRate", Message: "too high"}
	}

	return nil
}

// Common validation errors
var (
	ErrEmptyKey          = errors.New("key cannot be empty")
	ErrInvalidKey        = errors.New("invalid key format")
	ErrInvalidTokenCount = errors.New("invalid token count")
	ErrInvalidIP         = errors.New("invalid IP address")
	ErrRequestTooLarge   = errors.New("request too large")
	ErrTooManyHeaders    = errors.New("too many headers")
)
