package tools

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/opencode-mit/gurl/internal/cache"
	"github.com/opencode-mit/gurl/internal/http"
)

func TestRegistry_GetDefinitions(t *testing.T) {
	cache := cache.NewMemoryCache(cache.DefaultCacheConfig())
	httpClient := http.NewClient(http.DefaultClientOptions())
	config := RegistryConfig{
		DefaultMaxSize: 50000,
		MaxTimeout:     5 * time.Minute,
	}

	registry := NewRegistry(cache, httpClient, config)
	definitions := registry.GetDefinitions()

	if len(definitions) != 2 {
		t.Errorf("expected 2 tool definitions, got %d", len(definitions))
	}

	// Check http.request tool
	var httpRequestDef *ToolDefinition
	var httpContinueDef *ToolDefinition

	for i := range definitions {
		if definitions[i].Name == "http.request" {
			httpRequestDef = &definitions[i]
		}
		if definitions[i].Name == "http.continue" {
			httpContinueDef = &definitions[i]
		}
	}

	if httpRequestDef == nil {
		t.Error("http.request tool not found")
	} else {
		if httpRequestDef.Description == "" {
			t.Error("http.request has empty description")
		}
		if httpRequestDef.InputSchema == nil {
			t.Error("http.request has nil input schema")
		}
	}

	if httpContinueDef == nil {
		t.Error("http.continue tool not found")
	} else {
		if httpContinueDef.Description == "" {
			t.Error("http.continue has empty description")
		}
		if httpContinueDef.InputSchema == nil {
			t.Error("http.continue has nil input schema")
		}
	}
}

func TestRegistry_GetHandler(t *testing.T) {
	cache := cache.NewMemoryCache(cache.DefaultCacheConfig())
	httpClient := http.NewClient(http.DefaultClientOptions())
	config := RegistryConfig{
		DefaultMaxSize: 50000,
		MaxTimeout:     5 * time.Minute,
	}

	registry := NewRegistry(cache, httpClient, config)

	// Test valid handler
	handler, err := registry.GetHandler("http.request")
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
	if handler == nil {
		t.Error("expected handler, got nil")
	}

	// Test invalid handler
	_, err = registry.GetHandler("invalid.tool")
	if err == nil {
		t.Error("expected error for invalid tool, got nil")
	}
}

func TestHTTPRequestHandler_Validate(t *testing.T) {
	tests := []struct {
		name      string
		params    map[string]any
		wantError bool
	}{
		{
			name: "valid GET request",
			params: map[string]any{
				"url":    "https://example.com",
				"method": "GET",
			},
			wantError: false,
		},
		{
			name: "valid POST with body",
			params: map[string]any{
				"url":    "https://example.com/api",
				"method": "POST",
				"body": map[string]any{
					"key": "value",
				},
			},
			wantError: false,
		},
		{
			name:      "missing url",
			params:    map[string]any{},
			wantError: true,
		},
		{
			name: "invalid method",
			params: map[string]any{
				"url":    "https://example.com",
				"method": "INVALID",
			},
			wantError: true,
		},
	}

	cache := cache.NewMemoryCache(cache.DefaultCacheConfig())
	httpClient := http.NewClient(http.DefaultClientOptions())
	config := RegistryConfig{
		DefaultMaxSize: 50000,
		MaxTimeout:     5 * time.Minute,
	}

	handler := &HTTPRequestHandler{
		cache:      cache,
		httpClient: httpClient,
		config:     config,
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			_, err := handler.Handle(ctx, tt.params)

			if tt.wantError && err == nil {
				t.Error("expected error, got nil")
			}
			if !tt.wantError && err != nil {
				// Note: Network errors are expected in tests without mock server
				// Only fail if it's a validation error (before network call)
				if err.Error() == "url is required" || err.Error()[:15] == "invalid request" {
					t.Errorf("unexpected validation error: %v", err)
				}
			}
		})
	}
}

func TestHTTPContinueHandler_Actions(t *testing.T) {
	// Create cache and store a test response
	testCache := cache.NewMemoryCache(cache.DefaultCacheConfig())

	testData := map[string]any{
		"name":    "test",
		"version": "1.0.0",
		"items": []any{
			map[string]any{"id": 1, "name": "item1"},
			map[string]any{"id": 2, "name": "item2"},
		},
	}
	testBody, _ := json.Marshal(testData)

	cached := &cache.CachedResponse{
		Body:        testBody,
		ContentType: "application/json",
		StatusCode:  200,
		URL:         "https://example.com/api",
	}

	responseID, err := testCache.Store(cached)
	if err != nil {
		t.Fatalf("failed to store test response: %v", err)
	}

	handler := &HTTPContinueHandler{
		cache: testCache,
	}

	tests := []struct {
		name      string
		params    map[string]any
		wantError bool
	}{
		{
			name: "next_chunk action",
			params: map[string]any{
				"response_id": responseID,
				"action":      "next_chunk",
				"chunk_size":  100,
			},
			wantError: false,
		},
		{
			name: "extract action",
			params: map[string]any{
				"response_id": responseID,
				"action":      "extract",
				"extract":     ".name",
			},
			wantError: false,
		},
		{
			name: "range action",
			params: map[string]any{
				"response_id": responseID,
				"action":      "range",
				"offset":      0,
				"chunk_size":  50,
			},
			wantError: false,
		},
		{
			name: "schema action",
			params: map[string]any{
				"response_id": responseID,
				"action":      "schema",
			},
			wantError: false,
		},
		{
			name: "keys action",
			params: map[string]any{
				"response_id": responseID,
				"action":      "keys",
			},
			wantError: false,
		},
		{
			name: "missing response_id",
			params: map[string]any{
				"action": "next_chunk",
			},
			wantError: true,
		},
		{
			name: "invalid response_id",
			params: map[string]any{
				"response_id": "invalid_id",
				"action":      "next_chunk",
			},
			wantError: true,
		},
		{
			name: "extract without extract param",
			params: map[string]any{
				"response_id": responseID,
				"action":      "extract",
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			result, err := handler.Handle(ctx, tt.params)

			if tt.wantError && err == nil {
				t.Error("expected error, got nil")
			}
			if !tt.wantError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if !tt.wantError && result == nil {
				t.Error("expected result, got nil")
			}
		})
	}
}

func TestHelperFunctions(t *testing.T) {
	t.Run("getStringOr", func(t *testing.T) {
		params := map[string]any{
			"exists": "value",
		}

		if got := getStringOr(params, "exists", "default"); got != "value" {
			t.Errorf("expected 'value', got '%s'", got)
		}
		if got := getStringOr(params, "missing", "default"); got != "default" {
			t.Errorf("expected 'default', got '%s'", got)
		}
	})

	t.Run("getIntOr", func(t *testing.T) {
		params := map[string]any{
			"int":     42,
			"int64":   int64(100),
			"float64": float64(200),
		}

		if got := getIntOr(params, "int", 0); got != 42 {
			t.Errorf("expected 42, got %d", got)
		}
		if got := getIntOr(params, "int64", 0); got != 100 {
			t.Errorf("expected 100, got %d", got)
		}
		if got := getIntOr(params, "float64", 0); got != 200 {
			t.Errorf("expected 200, got %d", got)
		}
		if got := getIntOr(params, "missing", 999); got != 999 {
			t.Errorf("expected 999, got %d", got)
		}
	})

	t.Run("getBoolOr", func(t *testing.T) {
		params := map[string]any{
			"true":  true,
			"false": false,
		}

		if got := getBoolOr(params, "true", false); got != true {
			t.Errorf("expected true, got %v", got)
		}
		if got := getBoolOr(params, "false", true); got != false {
			t.Errorf("expected false, got %v", got)
		}
		if got := getBoolOr(params, "missing", true); got != true {
			t.Errorf("expected true, got %v", got)
		}
	})

	t.Run("getMapOr", func(t *testing.T) {
		params := map[string]any{
			"map": map[string]any{
				"key1": "value1",
				"key2": "value2",
			},
		}

		result := getMapOr(params, "map", nil)
		if result == nil {
			t.Error("expected map, got nil")
		}
		if result["key1"] != "value1" {
			t.Errorf("expected 'value1', got '%s'", result["key1"])
		}

		defaultMap := map[string]string{"default": "value"}
		result = getMapOr(params, "missing", defaultMap)
		if result["default"] != "value" {
			t.Error("expected default map")
		}
	})
}

func TestInferJSONSchema(t *testing.T) {
	tests := []struct {
		name     string
		input    any
		wantType string
	}{
		{
			name:     "null",
			input:    nil,
			wantType: "null",
		},
		{
			name:     "boolean",
			input:    true,
			wantType: "boolean",
		},
		{
			name:     "number",
			input:    42.0,
			wantType: "number",
		},
		{
			name:     "string",
			input:    "hello",
			wantType: "string",
		},
		{
			name:     "array",
			input:    []any{1, 2, 3},
			wantType: "array",
		},
		{
			name: "object",
			input: map[string]any{
				"name": "test",
			},
			wantType: "object",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema := inferJSONSchema(tt.input)
			if schema["type"] != tt.wantType {
				t.Errorf("expected type '%s', got '%s'", tt.wantType, schema["type"])
			}
		})
	}
}

func TestExtractKeysRecursive(t *testing.T) {
	input := map[string]any{
		"name": "test",
		"nested": map[string]any{
			"field1": "value1",
			"field2": "value2",
		},
		"array": []any{
			map[string]any{
				"id":   1,
				"name": "item",
			},
		},
	}

	keys := extractKeysRecursive(input, "")

	// Check that we got some keys
	if len(keys) == 0 {
		t.Error("expected keys, got empty slice")
	}

	// Check for specific keys
	hasName := false
	hasNested := false
	for _, k := range keys {
		if k == "name" {
			hasName = true
		}
		if k == "nested" {
			hasNested = true
		}
	}

	if !hasName {
		t.Error("expected to find 'name' key")
	}
	if !hasNested {
		t.Error("expected to find 'nested' key")
	}
}
