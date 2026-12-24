// Package clientutil provides HTTP client middleware for common functionality
// like rate limiting, logging, and user agent management.
package clientutil

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"
)

type Middleware func(http.RoundTripper) http.RoundTripper

func Chain(middlewares ...Middleware) Middleware {
	if len(middlewares) == 1 {
		return middlewares[0]
	}
	return func(final http.RoundTripper) http.RoundTripper {
		for _, middleware := range slices.Backward(middlewares) {
			final = middleware(final)
		}
		return final
	}
}

func WithLogging(logger *slog.Logger) Middleware {
	return func(next http.RoundTripper) http.RoundTripper {
		return RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			start := time.Now()
			resp, err := next.RoundTrip(r)
			if err != nil {
				return nil, err
			}
			logger.DebugContext(r.Context(), "response", "status", resp.StatusCode, "url", r.URL, "took", time.Since(start))
			return resp, nil
		})
	}
}

type retryBodyReplayKey struct{}

// WithRetryBodyReplay allows WithRetry to resend a request body using the
// request's GetBody function. Requests with a body are never retried unless
// their context carries this marker, so callers must only opt in when sending
// the same body again is safe (for example idempotent lookups).
func WithRetryBodyReplay(ctx context.Context) context.Context {
	return context.WithValue(ctx, retryBodyReplayKey{}, struct{}{})
}

func retryBodyReplayAllowed(ctx context.Context) bool {
	return ctx.Value(retryBodyReplayKey{}) != nil
}

// WithRetry retries requests that receive 429 Too Many Requests or 503
// Service Unavailable, up to maxAttempts total attempts. Requests without a
// body (such as GET) are always retried. Requests with a body are only retried
// when their context was marked with WithRetryBodyReplay and the request has a
// replayable GetBody function; otherwise the response is returned immediately.
// Retry-After is honoured, including zero-second delays.
func WithRetry(maxAttempts int) Middleware {
	return func(next http.RoundTripper) http.RoundTripper {
		return RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			replayBody := r.Body == nil || (retryBodyReplayAllowed(r.Context()) && r.GetBody != nil)
			for attempt := 1; ; attempt++ {
				req := r
				if attempt > 1 && r.Body != nil {
					body, err := r.GetBody()
					if err != nil {
						return nil, fmt.Errorf("rewind request body: %w", err)
					}
					req = r.Clone(r.Context())
					req.Body = body
				}

				resp, err := next.RoundTrip(req)
				if err != nil {
					return nil, err
				}
				if (resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable) || attempt >= maxAttempts || !replayBody {
					return resp, nil
				}

				wait := time.Duration(attempt) * time.Second
				if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs >= 0 {
					wait = time.Duration(secs) * time.Second
				}
				resp.Body.Close()

				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-time.After(wait):
				}
			}
		})
	}
}

func WithUserAgent(userAgent string) Middleware {
	if userAgent == "" {
		return Passthrough
	}

	const header = "User-Agent"

	return func(next http.RoundTripper) http.RoundTripper {
		return RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get(header) == "" {
				r.Header.Set(header, userAgent)
			}
			return next.RoundTrip(r)
		})
	}
}

func Passthrough(next http.RoundTripper) http.RoundTripper {
	return next
}

type RoundTripFunc func(*http.Request) (*http.Response, error)

func (f RoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func Wrap(c *http.Client, mw Middleware) *http.Client {
	if c == nil {
		c = &http.Client{}
	}
	if c.Transport == nil {
		c.Transport = http.DefaultTransport
	}
	c.Transport = mw(c.Transport)
	return c
}
