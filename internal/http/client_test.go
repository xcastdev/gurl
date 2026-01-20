package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestDefaultClientOptions(t *testing.T) {
	opts := DefaultClientOptions()

	if opts.ConnectTimeout != 10*time.Second {
		t.Errorf("ConnectTimeout = %v, want 10s", opts.ConnectTimeout)
	}
	if opts.ReadTimeout != 30*time.Second {
		t.Errorf("ReadTimeout = %v, want 30s", opts.ReadTimeout)
	}
	if opts.TotalTimeout != 60*time.Second {
		t.Errorf("TotalTimeout = %v, want 60s", opts.TotalTimeout)
	}
	if opts.MaxRetries != 0 {
		t.Errorf("MaxRetries = %d, want 0", opts.MaxRetries)
	}
	if !opts.FollowRedirects {
		t.Error("FollowRedirects = false, want true")
	}
	if opts.MaxRedirects != 10 {
		t.Errorf("MaxRedirects = %d, want 10", opts.MaxRedirects)
	}
	if opts.UserAgent != "gurl/1.0" {
		t.Errorf("UserAgent = %s, want gurl/1.0", opts.UserAgent)
	}
}

func TestNewClient(t *testing.T) {
	opts := DefaultClientOptions()
	client := NewClient(opts)

	if client == nil {
		t.Fatal("NewClient returned nil")
	}
	if client.httpClient == nil {
		t.Fatal("httpClient is nil")
	}
	if client.options.ConnectTimeout != opts.ConnectTimeout {
		t.Error("options not properly set")
	}
}

func TestClient_DoSimpleGET(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("Method = %s, want GET", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"message": "success"}`)
	}))
	defer server.Close()

	client := NewClient(DefaultClientOptions())
	req := NewRequest("GET", server.URL)

	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	if resp.Response.Status != 200 {
		t.Errorf("Status = %d, want 200", resp.Response.Status)
	}
	if resp.TimingMS < 0 {
		t.Errorf("TimingMS = %d, want >= 0", resp.TimingMS)
	}
	if resp.Size.BodyBytes <= 0 {
		t.Errorf("BodyBytes = %d, want > 0", resp.Size.BodyBytes)
	}
}

func TestClient_DoWithHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer token123" {
			t.Errorf("Authorization = %s, want Bearer token123", auth)
		}
		customHeader := r.Header.Get("X-Custom")
		if customHeader != "test-value" {
			t.Errorf("X-Custom = %s, want test-value", customHeader)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(DefaultClientOptions())
	req := NewRequest("GET", server.URL).
		WithHeader("Authorization", "Bearer token123").
		WithHeader("X-Custom", "test-value")

	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if resp.Response.Status != 200 {
		t.Errorf("Status = %d, want 200", resp.Response.Status)
	}
}

func TestClient_DoWithJSONBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Content-Type = %s, want application/json", r.Header.Get("Content-Type"))
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("Failed to decode body: %v", err)
		}
		if body["name"] != "test" {
			t.Errorf("name = %v, want test", body["name"])
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status": "created"}`)
	}))
	defer server.Close()

	client := NewClient(DefaultClientOptions())
	req := NewRequest("POST", server.URL).
		WithJSONBody(map[string]any{
			"name": "test",
			"age":  25,
		})

	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if resp.Response.Status != 200 {
		t.Errorf("Status = %d, want 200", resp.Response.Status)
	}
}

func TestClient_DoWithTimeout(t *testing.T) {
	// Server that delays response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// Client with very short timeout
	opts := DefaultClientOptions()
	opts.TotalTimeout = 50 * time.Millisecond
	client := NewClient(opts)

	req := NewRequest("GET", server.URL)

	resp, err := client.Do(context.Background(), req)
	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}
	if !strings.Contains(err.Error(), "timeout") && !strings.Contains(err.Error(), "deadline") {
		t.Errorf("Error should mention timeout/deadline, got: %v", err)
	}
	// Response should still be returned with error metadata
	if resp == nil {
		t.Error("Response should not be nil even on error")
	} else if resp.Error == nil {
		t.Error("Response.Error should be set on timeout")
	}
}

func TestClient_DoWithRetries(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusServiceUnavailable) // 503 - retryable
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"success": true}`)
	}))
	defer server.Close()

	opts := DefaultClientOptions()
	opts.MaxRetries = 3
	opts.RetryBackoff = 10 * time.Millisecond
	client := NewClient(opts)

	req := NewRequest("GET", server.URL)

	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
	if resp.Response.Status != 200 {
		t.Errorf("Status = %d, want 200", resp.Response.Status)
	}
}

func TestClient_DoWithMaxRetriesExceeded(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusServiceUnavailable) // Always fail
	}))
	defer server.Close()

	opts := DefaultClientOptions()
	opts.MaxRetries = 2
	opts.RetryBackoff = 10 * time.Millisecond
	client := NewClient(opts)

	req := NewRequest("GET", server.URL)

	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v (should succeed with 503 status)", err)
	}

	if attempts != 3 { // Initial + 2 retries
		t.Errorf("attempts = %d, want 3", attempts)
	}
	if resp.Response.Status != 503 {
		t.Errorf("Status = %d, want 503", resp.Response.Status)
	}
}

func TestClient_DoWithRedirects(t *testing.T) {
	redirectCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirectCount < 2 {
			redirectCount++
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"redirected": true}`)
	}))
	defer server.Close()

	opts := DefaultClientOptions()
	opts.FollowRedirects = true
	opts.MaxRedirects = 10
	client := NewClient(opts)

	req := NewRequest("GET", server.URL)

	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	if resp.Response.Status != 200 {
		t.Errorf("Status = %d, want 200", resp.Response.Status)
	}
	if redirectCount < 2 {
		t.Errorf("redirectCount = %d, want >= 2", redirectCount)
	}
}

func TestClient_DoWithoutFollowingRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/redirected", http.StatusFound)
	}))
	defer server.Close()

	opts := DefaultClientOptions()
	opts.FollowRedirects = false
	client := NewClient(opts)

	req := NewRequest("GET", server.URL)

	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	if resp.Response.Status != 302 {
		t.Errorf("Status = %d, want 302", resp.Response.Status)
	}
}

func TestClient_DoWithRateLimiting(t *testing.T) {
	callTimes := []time.Time{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callTimes = append(callTimes, time.Now())
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	opts := DefaultClientOptions()
	// Allow 2 requests per second
	opts.RateLimiter = rate.NewLimiter(2, 1)
	client := NewClient(opts)

	// Make 3 requests
	for i := 0; i < 3; i++ {
		req := NewRequest("GET", server.URL)
		_, err := client.Do(context.Background(), req)
		if err != nil {
			t.Fatalf("Request %d error = %v", i, err)
		}
	}

	// Check that requests were rate limited
	if len(callTimes) != 3 {
		t.Errorf("callTimes length = %d, want 3", len(callTimes))
	}
	if len(callTimes) >= 3 {
		// Third request should be delayed by ~500ms from second request
		delay := callTimes[2].Sub(callTimes[1])
		if delay < 400*time.Millisecond {
			t.Errorf("Rate limiting too lenient: delay = %v, want >= 400ms", delay)
		}
	}
}

func TestClient_DoWithContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(DefaultClientOptions())
	req := NewRequest("GET", server.URL)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	resp, err := client.Do(ctx, req)
	if err == nil {
		t.Fatal("Expected context cancellation error, got nil")
	}
	if resp == nil {
		t.Error("Response should not be nil even on context cancellation")
	} else if resp.Error == nil {
		t.Error("Response.Error should be set on context cancellation")
	}
}

func TestClient_UserAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")
		if ua != "gurl/1.0" {
			t.Errorf("User-Agent = %s, want gurl/1.0", ua)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(DefaultClientOptions())
	req := NewRequest("GET", server.URL)

	_, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
}

func TestClient_CustomUserAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.Header.Get("User-Agent")
		if ua != "custom-agent/2.0" {
			t.Errorf("User-Agent = %s, want custom-agent/2.0", ua)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	opts := DefaultClientOptions()
	opts.UserAgent = "custom-agent/2.0"
	client := NewClient(opts)
	req := NewRequest("GET", server.URL)

	_, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
}

func TestRequest_Validate(t *testing.T) {
	tests := []struct {
		name    string
		req     *Request
		wantErr bool
	}{
		{
			name: "valid GET request",
			req: &Request{
				Method: "GET",
				URL:    "https://example.com",
			},
			wantErr: false,
		},
		{
			name: "valid POST request",
			req: &Request{
				Method: "POST",
				URL:    "https://example.com/api",
			},
			wantErr: false,
		},
		{
			name: "missing URL",
			req: &Request{
				Method: "GET",
			},
			wantErr: true,
		},
		{
			name: "missing method",
			req: &Request{
				URL: "https://example.com",
			},
			wantErr: true,
		},
		{
			name: "invalid method",
			req: &Request{
				Method: "INVALID",
				URL:    "https://example.com",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestResponse_ParseBody(t *testing.T) {
	tests := []struct {
		name        string
		body        []byte
		contentType string
		wantType    string
	}{
		{
			name:        "JSON response",
			body:        []byte(`{"key": "value"}`),
			contentType: "application/json",
			wantType:    "map",
		},
		{
			name:        "text response",
			body:        []byte("Hello, World!"),
			contentType: "text/plain",
			wantType:    "string",
		},
		{
			name:        "binary response",
			body:        []byte{0x00, 0x01, 0x02},
			contentType: "application/octet-stream",
			wantType:    "bytes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &Response{
				Response: ResponseMeta{
					Headers: map[string]string{
						"Content-Type": tt.contentType,
					},
					Body: tt.body,
				},
			}

			err := resp.ParseBody()
			if err != nil {
				t.Fatalf("ParseBody() error = %v", err)
			}

			switch tt.wantType {
			case "map":
				if _, ok := resp.Response.Body.(map[string]any); !ok {
					t.Errorf("Body type = %T, want map[string]any", resp.Response.Body)
				}
			case "string":
				if _, ok := resp.Response.Body.(string); !ok {
					t.Errorf("Body type = %T, want string", resp.Response.Body)
				}
			case "bytes":
				if _, ok := resp.Response.Body.([]byte); !ok {
					t.Errorf("Body type = %T, want []byte", resp.Response.Body)
				}
			}
		})
	}
}

func TestResponse_StatusChecks(t *testing.T) {
	tests := []struct {
		status        int
		wantSuccess   bool
		wantClientErr bool
		wantServerErr bool
	}{
		{status: 200, wantSuccess: true, wantClientErr: false, wantServerErr: false},
		{status: 201, wantSuccess: true, wantClientErr: false, wantServerErr: false},
		{status: 400, wantSuccess: false, wantClientErr: true, wantServerErr: false},
		{status: 404, wantSuccess: false, wantClientErr: true, wantServerErr: false},
		{status: 500, wantSuccess: false, wantClientErr: false, wantServerErr: true},
		{status: 503, wantSuccess: false, wantClientErr: false, wantServerErr: true},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("status_%d", tt.status), func(t *testing.T) {
			resp := &Response{
				Response: ResponseMeta{
					Status: tt.status,
				},
			}

			if got := resp.IsSuccess(); got != tt.wantSuccess {
				t.Errorf("IsSuccess() = %v, want %v", got, tt.wantSuccess)
			}
			if got := resp.IsClientError(); got != tt.wantClientErr {
				t.Errorf("IsClientError() = %v, want %v", got, tt.wantClientErr)
			}
			if got := resp.IsServerError(); got != tt.wantServerErr {
				t.Errorf("IsServerError() = %v, want %v", got, tt.wantServerErr)
			}
		})
	}
}

func TestResponse_ToJSON(t *testing.T) {
	resp := &Response{
		Request: RequestMeta{
			Method: "GET",
			URL:    "https://example.com",
		},
		Response: ResponseMeta{
			Status:     200,
			StatusText: "200 OK",
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       map[string]any{"message": "success"},
		},
		TimingMS: 123,
		Size: SizeMeta{
			BodyBytes:     100,
			OriginalBytes: 100,
			Truncated:     false,
		},
	}

	data, err := resp.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() error = %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}

	if parsed["timing_ms"] != float64(123) {
		t.Errorf("timing_ms = %v, want 123", parsed["timing_ms"])
	}
}

func TestCalculateBackoff(t *testing.T) {
	opts := DefaultClientOptions()
	opts.RetryBackoff = 1 * time.Second
	opts.RetryMaxBackoff = 10 * time.Second
	client := NewClient(opts)

	tests := []struct {
		attempt int
		wantMin time.Duration
		wantMax time.Duration
	}{
		{attempt: 1, wantMin: 800 * time.Millisecond, wantMax: 2500 * time.Millisecond},    // ~1s with jitter
		{attempt: 2, wantMin: 1500 * time.Millisecond, wantMax: 3000 * time.Millisecond},   // ~2s with jitter
		{attempt: 3, wantMin: 3000 * time.Millisecond, wantMax: 5000 * time.Millisecond},   // ~4s with jitter
		{attempt: 10, wantMin: 7500 * time.Millisecond, wantMax: 12500 * time.Millisecond}, // capped at 10s
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("attempt_%d", tt.attempt), func(t *testing.T) {
			backoff := client.calculateBackoff(tt.attempt)
			if backoff < tt.wantMin || backoff > tt.wantMax {
				t.Errorf("calculateBackoff(%d) = %v, want between %v and %v",
					tt.attempt, backoff, tt.wantMin, tt.wantMax)
			}
		})
	}
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "nil error",
			err:  nil,
			want: "",
		},
		{
			name: "deadline exceeded",
			err:  context.DeadlineExceeded,
			want: "timeout",
		},
		{
			name: "canceled",
			err:  context.Canceled,
			want: "canceled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyError(tt.err)
			if got != tt.want {
				t.Errorf("classifyError() = %v, want %v", got, tt.want)
			}
		})
	}
}
