package circuitbreaker

import (
	"context"
	"errors"
	"sync"
	"time"
)

// State represents the circuit breaker state.
type State int

const (
	StateClosed State = iota
	StateOpen
	StateHalfOpen
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

// Config holds circuit breaker configuration.
type Config struct {
	MaxFailures      int           // Maximum failures before opening circuit
	Timeout          time.Duration // Time to wait before trying half-open
	SuccessThreshold int           // Successes needed in half-open to close circuit
	FailureThreshold float64       // Failure rate threshold (0.0 to 1.0)
	WindowSize       time.Duration // Time window for failure rate calculation
}

// DefaultConfig returns a sensible default configuration.
func DefaultConfig() Config {
	return Config{
		MaxFailures:      5,
		Timeout:          30 * time.Second,
		SuccessThreshold: 3,
		FailureThreshold: 0.5,
		WindowSize:       60 * time.Second,
	}
}

// CircuitBreaker implements the circuit breaker pattern.
type CircuitBreaker struct {
	config          Config
	state           State
	failures        int
	successes       int
	requests        int
	lastFailure     time.Time
	lastStateChange time.Time
	mu              sync.RWMutex
}

// New creates a new circuit breaker with the given configuration.
func New(config Config) *CircuitBreaker {
	return &CircuitBreaker{
		config:          config,
		state:           StateClosed,
		lastStateChange: time.Now(),
	}
}

// Execute executes a function with circuit breaker protection.
func (cb *CircuitBreaker) Execute(fn func() error) error {
	state := cb.getState()

	switch state {
	case StateOpen:
		if time.Since(cb.lastFailure) > cb.config.Timeout {
			cb.setState(StateHalfOpen)
			state = StateHalfOpen
		} else {
			return ErrCircuitOpen
		}
	case StateHalfOpen:
		// Allow limited requests to test the service
	case StateClosed:
		// Normal operation
	}

	err := fn()
	cb.recordResult(err)
	return err
}

// ExecuteWithContext executes a function with context and circuit breaker protection.
func (cb *CircuitBreaker) ExecuteWithContext(ctx context.Context, fn func() error) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	return cb.Execute(fn)
}

// getState returns the current circuit breaker state.
func (cb *CircuitBreaker) getState() State {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// setState sets the circuit breaker state.
func (cb *CircuitBreaker) setState(newState State) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state != newState {
		cb.state = newState
		cb.lastStateChange = time.Now()
		cb.resetCounters()
	}
}

// recordResult records the result of an operation.
func (cb *CircuitBreaker) recordResult(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := time.Now()

	switch cb.state {
	case StateClosed:
		if err != nil {
			cb.failures++
			cb.lastFailure = now

			if cb.failures >= cb.config.MaxFailures {
				cb.setState(StateOpen)
			}
		} else {
			cb.failures = 0 // Reset failure count on success
		}

	case StateHalfOpen:
		if err != nil {
			cb.failures++
			cb.lastFailure = now
			cb.setState(StateOpen)
		} else {
			cb.successes++
			if cb.successes >= cb.config.SuccessThreshold {
				cb.setState(StateClosed)
			}
		}

	case StateOpen:
		// In open state, we don't record results
	}
}

// resetCounters resets the internal counters.
func (cb *CircuitBreaker) resetCounters() {
	cb.failures = 0
	cb.successes = 0
	cb.requests = 0
}

// State returns the current circuit breaker state.
func (cb *CircuitBreaker) State() State {
	return cb.getState()
}

// Failures returns the current failure count.
func (cb *CircuitBreaker) Failures() int {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.failures
}

// Successes returns the current success count.
func (cb *CircuitBreaker) Successes() int {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.successes
}

// LastFailure returns the time of the last failure.
func (cb *CircuitBreaker) LastFailure() time.Time {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.lastFailure
}

// LastStateChange returns the time of the last state change.
func (cb *CircuitBreaker) LastStateChange() time.Time {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.lastStateChange
}

// Stats returns circuit breaker statistics.
func (cb *CircuitBreaker) Stats() Stats {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	return Stats{
		State:           cb.state,
		Failures:        cb.failures,
		Successes:       cb.successes,
		Requests:        cb.requests,
		LastFailure:     cb.lastFailure,
		LastStateChange: cb.lastStateChange,
		FailureRate:     cb.calculateFailureRate(),
	}
}

// calculateFailureRate calculates the current failure rate.
func (cb *CircuitBreaker) calculateFailureRate() float64 {
	total := cb.failures + cb.successes
	if total == 0 {
		return 0.0
	}
	return float64(cb.failures) / float64(total)
}

// Stats contains circuit breaker statistics.
type Stats struct {
	State           State     `json:"state"`
	Failures        int       `json:"failures"`
	Successes       int       `json:"successes"`
	Requests        int       `json:"requests"`
	LastFailure     time.Time `json:"last_failure"`
	LastStateChange time.Time `json:"last_state_change"`
	FailureRate     float64   `json:"failure_rate"`
}

// Common errors
var (
	ErrCircuitOpen = errors.New("circuit breaker is open")
)

// IsCircuitOpenError returns true if the error is a circuit open error.
func IsCircuitOpenError(err error) bool {
	return errors.Is(err, ErrCircuitOpen)
}
