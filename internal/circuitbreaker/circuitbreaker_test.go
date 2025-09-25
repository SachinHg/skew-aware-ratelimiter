package circuitbreaker

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCircuitBreaker_Execute(t *testing.T) {
	cb := New(DefaultConfig())

	t.Run("successful execution", func(t *testing.T) {
		err := cb.Execute(func() error {
			return nil
		})

		if err != nil {
			t.Errorf("Execute() error = %v, want nil", err)
		}

		if cb.State() != StateClosed {
			t.Errorf("State() = %v, want %v", cb.State(), StateClosed)
		}
	})

	t.Run("failed execution", func(t *testing.T) {
		cb = New(DefaultConfig())
		mockErr := errors.New("test error")

		err := cb.Execute(func() error {
			return mockErr
		})

		if err != mockErr {
			t.Errorf("Execute() error = %v, want %v", err, mockErr)
		}

		if cb.Failures() != 1 {
			t.Errorf("Failures() = %d, want 1", cb.Failures())
		}
	})

	t.Run("circuit opens after max failures", func(t *testing.T) {
		config := DefaultConfig()
		config.MaxFailures = 3
		cb = New(config)

		mockErr := errors.New("test error")

		// Execute 3 failures
		for i := 0; i < 3; i++ {
			cb.Execute(func() error {
				return mockErr
			})
		}

		if cb.State() != StateOpen {
			t.Errorf("State() = %v, want %v", cb.State(), StateOpen)
		}

		// Next execution should return circuit open error
		err := cb.Execute(func() error {
			return nil
		})

		if !IsCircuitOpenError(err) {
			t.Errorf("Execute() error = %v, want circuit open error", err)
		}
	})
}

func TestCircuitBreaker_ExecuteWithContext(t *testing.T) {
	cb := New(DefaultConfig())

	t.Run("successful execution with context", func(t *testing.T) {
		ctx := context.Background()
		err := cb.ExecuteWithContext(ctx, func() error {
			return nil
		})

		if err != nil {
			t.Errorf("ExecuteWithContext() error = %v, want nil", err)
		}
	})

	t.Run("context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := cb.ExecuteWithContext(ctx, func() error {
			return nil
		})

		if err != context.Canceled {
			t.Errorf("ExecuteWithContext() error = %v, want context.Canceled", err)
		}
	})

	t.Run("context timeout", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
		defer cancel()

		// Wait for timeout
		time.Sleep(1 * time.Millisecond)

		err := cb.ExecuteWithContext(ctx, func() error {
			return nil
		})

		if err != context.DeadlineExceeded {
			t.Errorf("ExecuteWithContext() error = %v, want context.DeadlineExceeded", err)
		}
	})
}

func TestCircuitBreaker_StateTransitions(t *testing.T) {
	config := DefaultConfig()
	config.MaxFailures = 2
	config.Timeout = 100 * time.Millisecond
	config.SuccessThreshold = 2
	cb := New(config)

	t.Run("closed to open transition", func(t *testing.T) {
		cb = New(config)
		mockErr := errors.New("test error")

		// Initial state should be closed
		if cb.State() != StateClosed {
			t.Errorf("Initial state = %v, want %v", cb.State(), StateClosed)
		}

		// Execute 2 failures to open circuit
		for i := 0; i < 2; i++ {
			cb.Execute(func() error {
				return mockErr
			})
		}

		if cb.State() != StateOpen {
			t.Errorf("State after failures = %v, want %v", cb.State(), StateOpen)
		}
	})

	t.Run("open to half-open transition", func(t *testing.T) {
		// Wait for timeout
		time.Sleep(150 * time.Millisecond)

		// Next execution should transition to half-open
		cb.Execute(func() error {
			return errors.New("test error")
		})

		if cb.State() != StateHalfOpen {
			t.Errorf("State after timeout = %v, want %v", cb.State(), StateHalfOpen)
		}
	})

	t.Run("half-open to closed transition", func(t *testing.T) {
		// Execute 2 successes to close circuit
		for i := 0; i < 2; i++ {
			cb.Execute(func() error {
				return nil
			})
		}

		if cb.State() != StateClosed {
			t.Errorf("State after successes = %v, want %v", cb.State(), StateClosed)
		}
	})

	t.Run("half-open to open transition", func(t *testing.T) {
		// Reset to half-open state
		config := DefaultConfig()
		config.MaxFailures = 1
		config.Timeout = 100 * time.Millisecond
		cb = New(config)

		// Open circuit
		cb.Execute(func() error {
			return errors.New("test error")
		})

		// Wait for timeout
		time.Sleep(150 * time.Millisecond)

		// Execute failure in half-open state
		cb.Execute(func() error {
			return errors.New("test error")
		})

		if cb.State() != StateOpen {
			t.Errorf("State after failure in half-open = %v, want %v", cb.State(), StateOpen)
		}
	})
}

func TestCircuitBreaker_Stats(t *testing.T) {
	cb := New(DefaultConfig())

	t.Run("initial stats", func(t *testing.T) {
		stats := cb.Stats()

		if stats.State != StateClosed {
			t.Errorf("Stats().State = %v, want %v", stats.State, StateClosed)
		}

		if stats.Failures != 0 {
			t.Errorf("Stats().Failures = %d, want 0", stats.Failures)
		}

		if stats.Successes != 0 {
			t.Errorf("Stats().Successes = %d, want 0", stats.Successes)
		}

		if stats.FailureRate != 0.0 {
			t.Errorf("Stats().FailureRate = %f, want 0.0", stats.FailureRate)
		}
	})

	t.Run("stats after executions", func(t *testing.T) {
		cb = New(DefaultConfig())

		// Execute success
		cb.Execute(func() error {
			return nil
		})

		// Execute failure
		cb.Execute(func() error {
			return errors.New("test error")
		})

		stats := cb.Stats()

		if stats.Failures != 1 {
			t.Errorf("Stats().Failures = %d, want 1", stats.Failures)
		}

		if stats.Successes != 1 {
			t.Errorf("Stats().Successes = %d, want 1", stats.Successes)
		}

		if stats.FailureRate != 0.5 {
			t.Errorf("Stats().FailureRate = %f, want 0.5", stats.FailureRate)
		}
	})
}

func TestCircuitBreaker_Reset(t *testing.T) {
	cb := New(DefaultConfig())

	// Execute some failures to change state
	for i := 0; i < 3; i++ {
		cb.Execute(func() error {
			return errors.New("test error")
		})
	}

	// Reset circuit breaker by creating a new one
	cb = New(DefaultConfig())

	if cb.State() != StateClosed {
		t.Errorf("State after reset = %v, want %v", cb.State(), StateClosed)
	}

	if cb.Failures() != 0 {
		t.Errorf("Failures after reset = %d, want 0", cb.Failures())
	}

	if cb.Successes() != 0 {
		t.Errorf("Successes after reset = %d, want 0", cb.Successes())
	}
}

func TestCircuitBreaker_IsCircuitOpenError(t *testing.T) {
	cb := New(DefaultConfig())

	// Open circuit
	for i := 0; i < 3; i++ {
		cb.Execute(func() error {
			return errors.New("test error")
		})
	}

	// Execute when circuit is open
	err := cb.Execute(func() error {
		return nil
	})

	if !IsCircuitOpenError(err) {
		t.Errorf("IsCircuitOpenError() = false, want true")
	}

	// Test with regular error
	regularErr := errors.New("regular error")
	if IsCircuitOpenError(regularErr) {
		t.Errorf("IsCircuitOpenError() = true, want false")
	}
}

func TestCircuitBreaker_ConcurrentAccess(t *testing.T) {
	cb := New(DefaultConfig())

	numGoroutines := 100
	results := make(chan error, numGoroutines)

	// Execute concurrent operations
	for i := 0; i < numGoroutines; i++ {
		go func() {
			err := cb.Execute(func() error {
				if i%2 == 0 {
					return nil
				}
				return errors.New("test error")
			})
			results <- err
		}()
	}

	// Collect results
	successCount := 0
	errorCount := 0
	circuitOpenCount := 0

	for i := 0; i < numGoroutines; i++ {
		err := <-results
		if err == nil {
			successCount++
		} else if IsCircuitOpenError(err) {
			circuitOpenCount++
		} else {
			errorCount++
		}
	}

	// Verify we have some results
	totalResults := successCount + errorCount + circuitOpenCount
	if totalResults != numGoroutines {
		t.Errorf("Total results = %d, want %d", totalResults, numGoroutines)
	}
}

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

	if config.MaxFailures != 5 {
		t.Errorf("MaxFailures = %d, want 5", config.MaxFailures)
	}

	if config.Timeout != 30*time.Second {
		t.Errorf("Timeout = %v, want %v", config.Timeout, 30*time.Second)
	}

	if config.SuccessThreshold != 3 {
		t.Errorf("SuccessThreshold = %d, want 3", config.SuccessThreshold)
	}

	if config.FailureThreshold != 0.5 {
		t.Errorf("FailureThreshold = %f, want 0.5", config.FailureThreshold)
	}

	if config.WindowSize != 60*time.Second {
		t.Errorf("WindowSize = %v, want %v", config.WindowSize, 60*time.Second)
	}
}

func TestState_String(t *testing.T) {
	tests := []struct {
		state State
		want  string
	}{
		{StateClosed, "closed"},
		{StateOpen, "open"},
		{StateHalfOpen, "half-open"},
		{State(999), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if tt.state.String() != tt.want {
				t.Errorf("State.String() = %v, want %v", tt.state.String(), tt.want)
			}
		})
	}
}
