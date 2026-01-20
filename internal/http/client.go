package http

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"time"

	"golang.org/x/time/rate"
)

// ClientOptions configures HTTP client behavior with smart timeouts and retry logic
type ClientOptions struct {
	// Timeouts (prevent hanging - key differentiator)
	ConnectTimeout time.Duration // Default: 10s
	ReadTimeout    time.Duration // Default: 30s
	TotalTimeout   time.Duration // Default: 60s

	// Retry logic
	MaxRetries        int           // Default: 0
	RetryBackoff      time.Duration // Default: 1s
	RetryMaxBackoff   time.Duration // Default: 30s
	RetryableStatuses []int         // Default: [429, 502, 503, 504]

	// Connection
	FollowRedirects bool // Default: true
	MaxRedirects    int  // Default: 10
	InsecureSkipTLS bool // Default: false

	// Rate limiting
	RateLimiter *rate.Limiter // Optional

	// User agent
	UserAgent string // Default: "gurl/1.0"
}

// DefaultClientOptions returns sensible defaults for preventing hangs
func DefaultClientOptions() ClientOptions {
	return ClientOptions{
		ConnectTimeout:    10 * time.Second,
		ReadTimeout:       30 * time.Second,
		TotalTimeout:      60 * time.Second,
		MaxRetries:        0,
		RetryBackoff:      1 * time.Second,
		RetryMaxBackoff:   30 * time.Second,
		RetryableStatuses: []int{429, 502, 503, 504},
		FollowRedirects:   true,
		MaxRedirects:      10,
		InsecureSkipTLS:   false,
		UserAgent:         "gurl/1.0",
	}
}

// Client is the HTTP client with configurable options
type Client struct {
	httpClient *http.Client
	options    ClientOptions
}

// NewClient creates a new HTTP client with the given options
func NewClient(opts ClientOptions) *Client {
	// Create custom transport with timeouts
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   opts.ConnectTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   opts.ConnectTimeout,
		ResponseHeaderTimeout: opts.ReadTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: opts.InsecureSkipTLS,
		},
	}

	// Configure redirect policy
	checkRedirect := func(req *http.Request, via []*http.Request) error {
		if !opts.FollowRedirects {
			return http.ErrUseLastResponse
		}
		if len(via) >= opts.MaxRedirects {
			return fmt.Errorf("stopped after %d redirects", opts.MaxRedirects)
		}
		return nil
	}

	httpClient := &http.Client{
		Transport:     transport,
		CheckRedirect: checkRedirect,
		Timeout:       opts.TotalTimeout,
	}

	return &Client{
		httpClient: httpClient,
		options:    opts,
	}
}

// Do executes an HTTP request with retry logic and timing
func (c *Client) Do(ctx context.Context, req *Request) (*Response, error) {
	start := time.Now()

	// Apply rate limiting if configured
	if c.options.RateLimiter != nil {
		if err := c.options.RateLimiter.Wait(ctx); err != nil {
			duration := time.Since(start).Milliseconds()
			return &Response{
				Request: RequestMeta{
					Method:  req.Method,
					URL:     req.URL,
					Headers: req.Headers,
				},
				TimingMS: duration,
				Error: &ErrorMeta{
					Code:    "rate_limit",
					Message: err.Error(),
				},
				Size: SizeMeta{
					BodyBytes:     0,
					OriginalBytes: 0,
					Truncated:     false,
				},
			}, fmt.Errorf("rate limiter: %w", err)
		}
	}

	var lastErr error
	var lastResp *Response
	attempts := c.options.MaxRetries + 1

	for attempt := 0; attempt < attempts; attempt++ {
		// Apply exponential backoff for retries
		if attempt > 0 {
			backoff := c.calculateBackoff(attempt)
			select {
			case <-ctx.Done():
				duration := time.Since(start).Milliseconds()
				return &Response{
					Request: RequestMeta{
						Method:  req.Method,
						URL:     req.URL,
						Headers: req.Headers,
					},
					TimingMS: duration,
					Error: &ErrorMeta{
						Code:    classifyError(ctx.Err()),
						Message: ctx.Err().Error(),
					},
					Size: SizeMeta{
						BodyBytes:     0,
						OriginalBytes: 0,
						Truncated:     false,
					},
				}, ctx.Err()
			case <-time.After(backoff):
			}
		}

		resp, err := c.doRequest(ctx, req, start)
		if err != nil {
			lastErr = err
			lastResp = resp // Keep the response even on error
			// Network errors are retryable
			if attempt < attempts-1 {
				continue
			}
			// Return the last response with error
			if lastResp != nil {
				return lastResp, fmt.Errorf("request failed after %d attempts: %w", attempts, err)
			}
			// Shouldn't happen, but fallback
			duration := time.Since(start).Milliseconds()
			return &Response{
				Request: RequestMeta{
					Method:  req.Method,
					URL:     req.URL,
					Headers: req.Headers,
				},
				TimingMS: duration,
				Error: &ErrorMeta{
					Code:    classifyError(err),
					Message: err.Error(),
				},
				Size: SizeMeta{
					BodyBytes:     0,
					OriginalBytes: 0,
					Truncated:     false,
				},
			}, fmt.Errorf("request failed after %d attempts: %w", attempts, err)
		}

		// Check if status code is retryable
		if attempt < attempts-1 && c.isRetryableStatus(resp.Response.Status) {
			lastErr = fmt.Errorf("retryable status code: %d", resp.Response.Status)
			lastResp = resp
			continue
		}

		return resp, nil
	}

	// If we exhausted retries but have a response, return it
	if lastResp != nil {
		return lastResp, lastErr
	}

	// Shouldn't happen, but return error response
	duration := time.Since(start).Milliseconds()
	return &Response{
		Request: RequestMeta{
			Method:  req.Method,
			URL:     req.URL,
			Headers: req.Headers,
		},
		TimingMS: duration,
		Error: &ErrorMeta{
			Code:    "unknown",
			Message: lastErr.Error(),
		},
		Size: SizeMeta{
			BodyBytes:     0,
			OriginalBytes: 0,
			Truncated:     false,
		},
	}, lastErr
}

// doRequest performs a single HTTP request
func (c *Client) doRequest(ctx context.Context, req *Request, startTime time.Time) (*Response, error) {
	// Build HTTP request
	httpReq, err := req.Build(ctx)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	// Set User-Agent if not already set
	if httpReq.Header.Get("User-Agent") == "" {
		httpReq.Header.Set("User-Agent", c.options.UserAgent)
	}

	// Execute request
	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		duration := time.Since(startTime).Milliseconds()
		return &Response{
			Request: RequestMeta{
				Method:  req.Method,
				URL:     req.URL,
				Headers: req.Headers,
			},
			TimingMS: duration,
			Error: &ErrorMeta{
				Code:    classifyError(err),
				Message: err.Error(),
			},
			Size: SizeMeta{
				BodyBytes:     0,
				OriginalBytes: 0,
				Truncated:     false,
			},
		}, fmt.Errorf("request failed: %w", err)
	}
	defer httpResp.Body.Close()

	// Read response body
	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	duration := time.Since(startTime).Milliseconds()

	// Build response
	resp := &Response{
		Request: RequestMeta{
			Method:  req.Method,
			URL:     req.URL,
			Headers: req.Headers,
		},
		Response: ResponseMeta{
			Status:     httpResp.StatusCode,
			StatusText: httpResp.Status,
			Headers:    flattenHeaders(httpResp.Header),
			Body:       body,
		},
		TimingMS: duration,
		Size: SizeMeta{
			BodyBytes:     len(body),
			OriginalBytes: len(body),
			Truncated:     false,
		},
	}

	return resp, nil
}

// calculateBackoff computes exponential backoff with jitter
func (c *Client) calculateBackoff(attempt int) time.Duration {
	backoff := float64(c.options.RetryBackoff) * math.Pow(2, float64(attempt-1))
	maxBackoff := float64(c.options.RetryMaxBackoff)

	if backoff > maxBackoff {
		backoff = maxBackoff
	}

	// Add jitter (±25%)
	jitter := backoff * 0.25 * (2*float64(time.Now().UnixNano()%100)/100 - 1)
	return time.Duration(backoff + jitter)
}

// isRetryableStatus checks if the status code is retryable
func (c *Client) isRetryableStatus(status int) bool {
	for _, retryable := range c.options.RetryableStatuses {
		if status == retryable {
			return true
		}
	}
	return false
}

// classifyError categorizes errors for structured error reporting
func classifyError(err error) string {
	if err == nil {
		return ""
	}

	switch {
	case err == context.DeadlineExceeded:
		return "timeout"
	case err == context.Canceled:
		return "canceled"
	default:
		// Check for network errors
		if netErr, ok := err.(net.Error); ok {
			if netErr.Timeout() {
				return "timeout"
			}
			return "network"
		}
		return "unknown"
	}
}

// flattenHeaders converts http.Header to map[string]string
func flattenHeaders(h http.Header) map[string]string {
	result := make(map[string]string, len(h))
	for k, v := range h {
		if len(v) > 0 {
			result[k] = v[0]
		}
	}
	return result
}
