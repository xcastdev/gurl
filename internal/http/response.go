package http

import (
	"encoding/json"
	"fmt"
)

// Response is the complete HTTP response wrapper with deterministic schema
type Response struct {
	Request  RequestMeta  `json:"request"`
	Response ResponseMeta `json:"response"`
	TimingMS int64        `json:"timing_ms"`
	Error    *ErrorMeta   `json:"error,omitempty"`
	Size     SizeMeta     `json:"size"`
}

// RequestMeta contains metadata about the request
type RequestMeta struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

// ResponseMeta contains the response data
type ResponseMeta struct {
	Status     int               `json:"status"`
	StatusText string            `json:"status_text"`
	Headers    map[string]string `json:"headers"`
	Body       any               `json:"body"`
}

// SizeMeta contains information about response size and truncation
type SizeMeta struct {
	BodyBytes        int    `json:"body_bytes"`
	OriginalBytes    int    `json:"original_bytes"`
	Truncated        bool   `json:"truncated"`
	Strategy         string `json:"strategy,omitempty"`
	ResponseID       string `json:"response_id,omitempty"`        // MCP mode
	FullResponsePath string `json:"full_response_path,omitempty"` // CLI mode
}

// ErrorMeta contains structured error information
type ErrorMeta struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ParseBody attempts to parse the response body based on Content-Type
func (r *Response) ParseBody() error {
	if r.Response.Body == nil {
		return nil
	}

	// If body is already parsed (not bytes), return
	switch r.Response.Body.(type) {
	case []byte:
		// Continue to parse
	default:
		return nil
	}

	bodyBytes := r.Response.Body.([]byte)
	contentType := r.Response.Headers["Content-Type"]
	if contentType == "" {
		contentType = r.Response.Headers["content-type"]
	}

	// Parse JSON responses
	if contains(contentType, "application/json") || contains(contentType, "text/json") {
		var parsed any
		if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
			// Keep as string if JSON parsing fails
			r.Response.Body = string(bodyBytes)
			return nil
		}
		r.Response.Body = parsed
		return nil
	}

	// Parse text responses as string
	if contains(contentType, "text/") {
		r.Response.Body = string(bodyBytes)
		return nil
	}

	// Keep binary data as bytes
	r.Response.Body = bodyBytes
	return nil
}

// ToJSON serializes the response to JSON
func (r *Response) ToJSON() ([]byte, error) {
	return json.Marshal(r)
}

// ToJSONPretty serializes the response to pretty JSON
func (r *Response) ToJSONPretty() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// IsSuccess returns true if the response status is 2xx
func (r *Response) IsSuccess() bool {
	return r.Response.Status >= 200 && r.Response.Status < 300
}

// IsClientError returns true if the response status is 4xx
func (r *Response) IsClientError() bool {
	return r.Response.Status >= 400 && r.Response.Status < 500
}

// IsServerError returns true if the response status is 5xx
func (r *Response) IsServerError() bool {
	return r.Response.Status >= 500 && r.Response.Status < 600
}

// HasError returns true if the response has an error
func (r *Response) HasError() bool {
	return r.Error != nil
}

// String returns a human-readable representation of the response
func (r *Response) String() string {
	if r.HasError() {
		return fmt.Sprintf("Error: %s - %s", r.Error.Code, r.Error.Message)
	}
	return fmt.Sprintf("%d %s (%dms)", r.Response.Status, r.Response.StatusText, r.TimingMS)
}

// contains is a helper to check if a string contains a substring (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) &&
		(s == substr || len(s) > len(substr) &&
			(s[:len(substr)] == substr ||
				indexOf(s, substr) >= 0))
}

// indexOf finds the index of a substring in a string
func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
