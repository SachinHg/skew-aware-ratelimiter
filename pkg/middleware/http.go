package middleware

import (
	"net/http"
	"strconv"

	"github.com/yourname/rl-prod/internal/limiter"
	"github.com/yourname/rl-prod/internal/validation"
)

// HTTPRateLimiter returns a middleware that applies rate limiting per keyFunc identity.
func HTTPRateLimiter(l limiter.Limiter, keyFunc func(r *http.Request) string) func(http.Handler) http.Handler {
	if keyFunc == nil {
		keyFunc = func(r *http.Request) string { return r.RemoteAddr }
	}

	validator := validation.NewValidator()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Validate the HTTP request
			if err := validator.ValidateRequest(r); err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error": "Invalid request", "message": "` + err.Error() + `"}`))
				return
			}

			key := keyFunc(r)

			// Validate the rate limiting key
			if err := validator.ValidateKey(key); err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error": "Invalid key", "message": "` + err.Error() + `"}`))
				return
			}

			dec, err := l.Allow(r.Context(), key)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"error": "Rate limiter error", "message": "` + err.Error() + `"}`))
				return
			}

			w.Header().Set("X-RateLimit-Limit", strconv.FormatInt(dec.Limit, 10))
			w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(dec.Remaining, 10))
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(int64(dec.ResetAfter.Seconds()), 10))

			if !dec.Allowed {
				if dec.RetryAfter > 0 {
					w.Header().Set("Retry-After", strconv.FormatInt(int64(dec.RetryAfter.Seconds()), 10))
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write([]byte(`{"error": "Rate limit exceeded", "retry_after": "` + dec.RetryAfter.String() + `"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
