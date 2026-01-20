package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/opencode-mit/gurl/internal/cache"
	"github.com/opencode-mit/gurl/internal/jq"
)

// HTTPContinueHandler handles the http.continue tool
type HTTPContinueHandler struct {
	cache *cache.MemoryCache
}

// Handle retrieves and processes cached response data
func (h *HTTPContinueHandler) Handle(ctx context.Context, params map[string]any) (any, error) {
	// Extract and validate parameters
	responseID := getStringOr(params, "response_id", "")
	if responseID == "" {
		return nil, fmt.Errorf("response_id is required")
	}

	action := getStringOr(params, "action", "next_chunk")

	// Get cached response
	cached, err := h.cache.Get(responseID)
	if err != nil {
		return nil, fmt.Errorf("cached response not found or expired: %w", err)
	}

	// Route to appropriate action handler
	switch action {
	case "next_chunk":
		return h.handleNextChunk(cached, params)
	case "extract":
		return h.handleExtract(cached, params)
	case "range":
		return h.handleRange(cached, params)
	case "schema":
		return h.handleSchema(cached, params)
	case "keys":
		return h.handleKeys(cached, params)
	default:
		return nil, fmt.Errorf("unknown action: %s", action)
	}
}

// handleNextChunk returns the next chunk of data from the cached response
func (h *HTTPContinueHandler) handleNextChunk(cached *cache.CachedResponse, params map[string]any) (any, error) {
	chunkSize := getIntOr(params, "chunk_size", 50000)
	offset := getIntOr(params, "offset", 0)

	if offset < 0 {
		offset = 0
	}
	if offset >= len(cached.Body) {
		return map[string]any{
			"response_id": cached.ID,
			"chunk":       "",
			"offset":      offset,
			"size":        0,
			"total_size":  len(cached.Body),
			"has_more":    false,
		}, nil
	}

	end := offset + chunkSize
	hasMore := true
	if end >= len(cached.Body) {
		end = len(cached.Body)
		hasMore = false
	}

	chunk := cached.Body[offset:end]

	// Try to parse chunk as JSON for better formatting
	var chunkData any
	if err := json.Unmarshal(chunk, &chunkData); err != nil {
		// Not JSON, return as string
		chunkData = string(chunk)
	}

	return map[string]any{
		"response_id": cached.ID,
		"chunk":       chunkData,
		"offset":      offset,
		"size":        len(chunk),
		"next_offset": end,
		"total_size":  len(cached.Body),
		"has_more":    hasMore,
	}, nil
}

// handleExtract applies a jq expression to the cached response
func (h *HTTPContinueHandler) handleExtract(cached *cache.CachedResponse, params map[string]any) (any, error) {
	expr := getStringOr(params, "extract", "")
	if expr == "" {
		return nil, fmt.Errorf("extract parameter is required for extract action")
	}

	// Apply jq expression
	extracted, err := jq.Apply(cached.Body, expr)
	if err != nil {
		return nil, fmt.Errorf("jq extract failed: %w", err)
	}

	return map[string]any{
		"response_id": cached.ID,
		"extracted":   extracted,
		"from_cache":  true,
	}, nil
}

// handleRange returns a specific byte range from the cached response
func (h *HTTPContinueHandler) handleRange(cached *cache.CachedResponse, params map[string]any) (any, error) {
	offset := getIntOr(params, "offset", 0)
	chunkSize := getIntOr(params, "chunk_size", 50000)

	if offset < 0 {
		offset = 0
	}
	if offset >= len(cached.Body) {
		return nil, fmt.Errorf("offset %d exceeds response size %d", offset, len(cached.Body))
	}

	end := offset + chunkSize
	if end > len(cached.Body) {
		end = len(cached.Body)
	}

	rangeData := cached.Body[offset:end]

	// Try to parse as JSON
	var parsedData any
	if err := json.Unmarshal(rangeData, &parsedData); err != nil {
		// Not JSON, return as string
		parsedData = string(rangeData)
	}

	return map[string]any{
		"response_id": cached.ID,
		"data":        parsedData,
		"offset":      offset,
		"size":        len(rangeData),
		"total_size":  len(cached.Body),
	}, nil
}

// handleSchema infers and returns the JSON schema of the cached response
func (h *HTTPContinueHandler) handleSchema(cached *cache.CachedResponse, params map[string]any) (any, error) {
	// Parse body as JSON
	var data any
	if err := json.Unmarshal(cached.Body, &data); err != nil {
		return nil, fmt.Errorf("response is not valid JSON")
	}

	// Infer schema
	schema := inferJSONSchema(data)

	return map[string]any{
		"response_id": cached.ID,
		"schema":      schema,
		"from_cache":  true,
	}, nil
}

// handleKeys extracts all object keys recursively from the cached response
func (h *HTTPContinueHandler) handleKeys(cached *cache.CachedResponse, params map[string]any) (any, error) {
	// Parse body as JSON
	var data any
	if err := json.Unmarshal(cached.Body, &data); err != nil {
		return nil, fmt.Errorf("response is not valid JSON")
	}

	// Extract keys recursively
	keys := extractKeysRecursive(data, "")

	return map[string]any{
		"response_id": cached.ID,
		"keys":        keys,
		"from_cache":  true,
	}, nil
}

// inferJSONSchema infers a JSON schema from a value
func inferJSONSchema(v any) map[string]any {
	if v == nil {
		return map[string]any{"type": "null"}
	}

	switch val := v.(type) {
	case bool:
		return map[string]any{"type": "boolean"}
	case float64, int, int64:
		return map[string]any{"type": "number"}
	case string:
		return map[string]any{"type": "string"}
	case []any:
		schema := map[string]any{"type": "array"}
		if len(val) > 0 {
			// Infer schema from first element
			schema["items"] = inferJSONSchema(val[0])
		}
		return schema
	case map[string]any:
		schema := map[string]any{
			"type":       "object",
			"properties": make(map[string]any),
		}
		properties := schema["properties"].(map[string]any)
		for k, v := range val {
			properties[k] = inferJSONSchema(v)
		}
		return schema
	default:
		// Use reflection for other types
		t := reflect.TypeOf(v)
		if t != nil {
			switch t.Kind() {
			case reflect.Slice, reflect.Array:
				return map[string]any{"type": "array"}
			case reflect.Map, reflect.Struct:
				return map[string]any{"type": "object"}
			}
		}
		return map[string]any{"type": "unknown"}
	}
}

// extractKeysRecursive extracts all keys from a JSON structure recursively
func extractKeysRecursive(v any, prefix string) []string {
	var keys []string

	switch val := v.(type) {
	case map[string]any:
		for k, child := range val {
			fullKey := k
			if prefix != "" {
				fullKey = prefix + "." + k
			}
			keys = append(keys, fullKey)
			// Recurse into nested objects/arrays
			childKeys := extractKeysRecursive(child, fullKey)
			keys = append(keys, childKeys...)
		}
	case []any:
		// For arrays, extract keys from first element to show structure
		if len(val) > 0 {
			indexKey := prefix + "[0]"
			childKeys := extractKeysRecursive(val[0], indexKey)
			keys = append(keys, childKeys...)
		}
	}

	return keys
}

// Helper to get content type from headers (case-insensitive)
func getCachedContentType(headers map[string]string) string {
	for k, v := range headers {
		if strings.ToLower(k) == "content-type" {
			return v
		}
	}
	return ""
}
