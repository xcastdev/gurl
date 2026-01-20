package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/opencode-mit/gurl/internal/cache"
	"github.com/opencode-mit/gurl/internal/http"
	"github.com/opencode-mit/gurl/internal/jq"
	"github.com/opencode-mit/gurl/internal/truncate"
)

// HTTPRequestHandler handles the http.request tool
type HTTPRequestHandler struct {
	cache      *cache.MemoryCache
	httpClient *http.Client
	config     RegistryConfig
}

// Handle executes an HTTP request with smart truncation and caching
func (h *HTTPRequestHandler) Handle(ctx context.Context, params map[string]any) (any, error) {
	// Extract and validate parameters
	url := getStringOr(params, "url", "")
	if url == "" {
		return nil, fmt.Errorf("url is required")
	}

	method := getStringOr(params, "method", "GET")
	maxSize := getIntOr(params, "max_size", h.config.DefaultMaxSize)
	timeoutMs := getIntOr(params, "timeout_ms", 30000)
	_ = getBoolOr(params, "follow_redirects", true) // TODO: Use in client options
	extractExpr := getStringOr(params, "extract", "")

	// Validate and clamp max_size
	maxSize = truncate.ValidateMaxSize(maxSize)

	// Validate timeout against max allowed
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout > h.config.MaxTimeout {
		timeout = h.config.MaxTimeout
	}

	// Build request
	req := &http.Request{
		Method:  method,
		URL:     url,
		Headers: getMapOr(params, "headers", nil),
		Body:    params["body"],
	}

	// Validate request
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid request: %w", err)
	}

	// Create request context with timeout
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Execute request
	resp, err := h.httpClient.Do(reqCtx, req)
	if err != nil {
		// Return response even on error (it may contain partial data)
		if resp != nil {
			return resp, nil
		}
		return nil, fmt.Errorf("request failed: %w", err)
	}

	// Parse body based on content type
	if err := resp.ParseBody(); err != nil {
		return nil, fmt.Errorf("parsing response body: %w", err)
	}

	// Apply jq extract if specified
	if extractExpr != "" {
		return h.applyExtract(resp, extractExpr)
	}

	// Check if truncation is needed
	bodyBytes, err := marshalToBytes(resp.Response.Body)
	if err != nil {
		return nil, fmt.Errorf("marshaling response body: %w", err)
	}

	if len(bodyBytes) <= maxSize {
		// No truncation needed
		resp.Size.BodyBytes = len(bodyBytes)
		resp.Size.OriginalBytes = len(bodyBytes)
		resp.Size.Truncated = false
		return resp, nil
	}

	// Truncation needed - cache full response first
	contentType := resp.Response.Headers["content-type"]
	if contentType == "" {
		contentType = resp.Response.Headers["Content-Type"]
	}

	cached := &cache.CachedResponse{
		Body:        bodyBytes,
		ContentType: contentType,
		StatusCode:  resp.Response.Status,
		Headers:     resp.Response.Headers,
		URL:         url,
	}

	responseID, err := h.cache.Store(cached)
	if err != nil {
		// If caching fails (e.g., response too large), still truncate but don't cache
		responseID = ""
	}

	// Apply truncation
	truncator := truncate.GetTruncator(contentType)
	truncResult, err := truncator.Truncate(bodyBytes, maxSize)
	if err != nil {
		return nil, fmt.Errorf("truncating response: %w", err)
	}

	// Parse truncated body
	var truncatedBody any
	if err := json.Unmarshal(truncResult.Data, &truncatedBody); err != nil {
		// If truncated result is not JSON, keep as string
		truncatedBody = string(truncResult.Data)
	}

	// Update response with truncated body and metadata
	resp.Response.Body = truncatedBody
	resp.Size.BodyBytes = len(truncResult.Data)
	resp.Size.OriginalBytes = truncResult.OriginalSize
	resp.Size.Truncated = truncResult.Truncated
	resp.Size.Strategy = truncResult.Strategy
	resp.Size.ResponseID = responseID

	return resp, nil
}

// applyExtract applies a jq expression to the response and returns the extracted data
func (h *HTTPRequestHandler) applyExtract(resp *http.Response, expr string) (any, error) {
	// Marshal body to bytes for jq processing
	bodyBytes, err := marshalToBytes(resp.Response.Body)
	if err != nil {
		return nil, fmt.Errorf("marshaling body for extraction: %w", err)
	}

	// Apply jq expression
	extracted, err := jq.Apply(bodyBytes, expr)
	if err != nil {
		return nil, fmt.Errorf("jq extract failed: %w", err)
	}

	// Return response with extracted body (no truncation/caching for extracted data)
	resp.Response.Body = extracted

	// Update size metadata
	extractedBytes, _ := marshalToBytes(extracted)
	resp.Size.BodyBytes = len(extractedBytes)
	resp.Size.OriginalBytes = len(bodyBytes)
	resp.Size.Truncated = false
	resp.Size.Strategy = "jq_extract"

	return resp, nil
}

// getContentType extracts content-type from headers (case-insensitive)
func getContentType(headers map[string]string) string {
	for k, v := range headers {
		if strings.ToLower(k) == "content-type" {
			return v
		}
	}
	return ""
}
