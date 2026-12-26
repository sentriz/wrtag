// Package clientutil provides HTTP client middleware for common functionality
// like rate limiting, logging, and user agent management.
package clientutil

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"syscall"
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

func WithRetry(maxAttempts int) Middleware {
	return func(next http.RoundTripper) http.RoundTripper {
		return RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			for attempt := 1; ; attempt++ {
				resp, err := next.RoundTrip(r)
				// a connection the server dropped is often fine a moment later, like a
				// busy server; a wrong host or certificate is not
				dropped := err != nil && r.Context().Err() == nil && isDropped(err)
				if err != nil && (!dropped || attempt >= maxAttempts || r.Body != nil) {
					return nil, err
				}
				if err == nil && ((resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable) || attempt >= maxAttempts || r.Body != nil) {
					return resp, nil
				}

				wait := time.Duration(attempt) * time.Second
				if resp != nil {
					if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
						wait = time.Duration(secs) * time.Second
					}
					resp.Body.Close()
				}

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

func isDropped(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET)
}
