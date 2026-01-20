package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Request represents an HTTP request to be sent
type Request struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    any               `json:"body,omitempty"`
}

// NewRequest creates a new HTTP request
func NewRequest(method, urlStr string) *Request {
	return &Request{
		Method:  strings.ToUpper(method),
		URL:     urlStr,
		Headers: make(map[string]string),
	}
}

// WithHeader adds a header to the request
func (r *Request) WithHeader(key, value string) *Request {
	if r.Headers == nil {
		r.Headers = make(map[string]string)
	}
	r.Headers[key] = value
	return r
}

// WithHeaders adds multiple headers to the request
func (r *Request) WithHeaders(headers map[string]string) *Request {
	if r.Headers == nil {
		r.Headers = make(map[string]string)
	}
	for k, v := range headers {
		r.Headers[k] = v
	}
	return r
}

// WithBody sets the request body
func (r *Request) WithBody(body any) *Request {
	r.Body = body
	return r
}

// WithJSONBody sets the request body as JSON and sets Content-Type header
func (r *Request) WithJSONBody(body any) *Request {
	r.Body = body
	r.WithHeader("Content-Type", "application/json")
	return r
}

// Build constructs an http.Request from this Request
func (r *Request) Build(ctx context.Context) (*http.Request, error) {
	// Validate URL
	parsedURL, err := url.Parse(r.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	// Ensure scheme is present
	if parsedURL.Scheme == "" {
		parsedURL.Scheme = "https"
	}

	// Build body reader
	var bodyReader io.Reader
	if r.Body != nil {
		bodyBytes, err := r.marshalBody()
		if err != nil {
			return nil, fmt.Errorf("marshaling body: %w", err)
		}
		bodyReader = bytes.NewReader(bodyBytes)
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, r.Method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	// Set headers
	for key, value := range r.Headers {
		req.Header.Set(key, value)
	}

	return req, nil
}

// marshalBody converts the body to bytes based on Content-Type
func (r *Request) marshalBody() ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}

	// If body is already bytes or string, use it directly
	switch v := r.Body.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	}

	// Check Content-Type to determine encoding
	contentType := r.Headers["Content-Type"]
	if contentType == "" {
		contentType = r.Headers["content-type"]
	}

	// Default to JSON encoding for objects
	if contentType == "" || strings.Contains(contentType, "application/json") {
		data, err := json.Marshal(r.Body)
		if err != nil {
			return nil, fmt.Errorf("marshaling JSON: %w", err)
		}
		return data, nil
	}

	// For other content types, try JSON as fallback
	data, err := json.Marshal(r.Body)
	if err != nil {
		return nil, fmt.Errorf("marshaling body: %w", err)
	}
	return data, nil
}

// Validate checks if the request is valid
func (r *Request) Validate() error {
	if r.URL == "" {
		return fmt.Errorf("URL is required")
	}

	if r.Method == "" {
		return fmt.Errorf("method is required")
	}

	// Validate method
	validMethods := []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
	valid := false
	for _, m := range validMethods {
		if r.Method == m {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("invalid method: %s", r.Method)
	}

	return nil
}
