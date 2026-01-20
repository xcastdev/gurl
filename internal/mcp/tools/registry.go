// Package tools provides MCP tool definitions and handlers for gurl.
//
// This package implements the http.request and http.continue tools
// that enable agents to make HTTP requests with smart truncation and
// continuation support via cached responses.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/opencode-mit/gurl/internal/cache"
	"github.com/opencode-mit/gurl/internal/http"
)

// ToolDefinition represents an MCP tool with its schema
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// ToolHandler is the interface for tool execution handlers
type ToolHandler interface {
	// Handle executes the tool with the given parameters
	Handle(ctx context.Context, params map[string]any) (any, error)
}

// Registry manages tool definitions and their handlers
type Registry struct {
	definitions []ToolDefinition
	handlers    map[string]ToolHandler
	cache       *cache.MemoryCache
	httpClient  *http.Client
	config      RegistryConfig
}

// RegistryConfig holds configuration for the tool registry
type RegistryConfig struct {
	DefaultMaxSize int           // Default max response size in bytes
	MaxTimeout     time.Duration // Maximum allowed request timeout
}

// NewRegistry creates a new tool registry
func NewRegistry(cache *cache.MemoryCache, httpClient *http.Client, config RegistryConfig) *Registry {
	r := &Registry{
		definitions: make([]ToolDefinition, 0),
		handlers:    make(map[string]ToolHandler),
		cache:       cache,
		httpClient:  httpClient,
		config:      config,
	}

	// Register tools
	r.registerHTTPRequestTool()
	r.registerHTTPContinueTool()

	return r
}

// GetDefinitions returns all registered tool definitions
func (r *Registry) GetDefinitions() []ToolDefinition {
	return r.definitions
}

// GetHandler returns the handler for a given tool name
func (r *Registry) GetHandler(name string) (ToolHandler, error) {
	handler, ok := r.handlers[name]
	if !ok {
		return nil, fmt.Errorf("tool not found: %s", name)
	}
	return handler, nil
}

// registerHTTPRequestTool registers the http.request tool
func (r *Registry) registerHTTPRequestTool() {
	def := ToolDefinition{
		Name: "http.request",
		Description: `Make HTTP request. Response auto-truncates to fit max_size budget.

Truncation is content-aware:
- JSON: Preserves structure, limits arrays, marks truncation points
- HTML: Extracts title, main text, links  
- CSV: Keeps header + first N rows
- XML: Keeps structure, truncates content
- Text: Line-aware truncation
- Binary: Returns metadata only (size, hash, mime type)

If truncated, use response_id with http.continue to get more data.`,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"method": map[string]any{
					"type":        "string",
					"enum":        []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"},
					"default":     "GET",
					"description": "HTTP method",
				},
				"url": map[string]any{
					"type":        "string",
					"description": "Target URL",
				},
				"headers": map[string]any{
					"type":        "object",
					"description": "HTTP headers as key-value pairs",
				},
				"body": map[string]any{
					"description": "Request body (object for JSON, string for raw)",
				},
				"timeout_ms": map[string]any{
					"type":        "integer",
					"default":     30000,
					"description": "Request timeout in milliseconds",
				},
				"max_size": map[string]any{
					"type":        "integer",
					"default":     50000,
					"description": "Max response body size in bytes. Truncates smartly if exceeded.",
				},
				"extract": map[string]any{
					"type":        "string",
					"description": "jq expression to extract specific data from response",
				},
				"follow_redirects": map[string]any{
					"type":        "boolean",
					"default":     true,
					"description": "Whether to follow HTTP redirects",
				},
			},
			"required": []string{"url"},
		},
	}

	handler := &HTTPRequestHandler{
		cache:      r.cache,
		httpClient: r.httpClient,
		config:     r.config,
	}

	r.definitions = append(r.definitions, def)
	r.handlers[def.Name] = handler
}

// registerHTTPContinueTool registers the http.continue tool
func (r *Registry) registerHTTPContinueTool() {
	def := ToolDefinition{
		Name: "http.continue",
		Description: `Get more data from a cached response without re-fetching.

Use this after receiving a truncated response with a response_id.

Actions:
- next_chunk: Get next chunk of data
- extract: Apply jq expression to cached response
- range: Get specific byte range
- schema: Get JSON schema of response
- keys: Get all object keys (recursive)`,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"response_id": map[string]any{
					"type":        "string",
					"description": "Response ID from previous truncated request",
				},
				"action": map[string]any{
					"type":        "string",
					"enum":        []string{"next_chunk", "extract", "range", "schema", "keys"},
					"default":     "next_chunk",
					"description": "Action to perform on cached response",
				},
				"chunk_size": map[string]any{
					"type":        "integer",
					"default":     50000,
					"description": "Bytes to return for next_chunk action",
				},
				"offset": map[string]any{
					"type":        "integer",
					"default":     0,
					"description": "Byte offset for range action",
				},
				"extract": map[string]any{
					"type":        "string",
					"description": "jq expression for extract action",
				},
			},
			"required": []string{"response_id"},
		},
	}

	handler := &HTTPContinueHandler{
		cache: r.cache,
	}

	r.definitions = append(r.definitions, def)
	r.handlers[def.Name] = handler
}

// Helper functions for parameter extraction with defaults

func getStringOr(params map[string]any, key string, defaultValue string) string {
	if v, ok := params[key]; ok && v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return defaultValue
}

func getIntOr(params map[string]any, key string, defaultValue int) int {
	if v, ok := params[key]; ok && v != nil {
		switch val := v.(type) {
		case int:
			return val
		case int64:
			return int(val)
		case float64:
			return int(val)
		}
	}
	return defaultValue
}

func getBoolOr(params map[string]any, key string, defaultValue bool) bool {
	if v, ok := params[key]; ok && v != nil {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return defaultValue
}

func getMapOr(params map[string]any, key string, defaultValue map[string]string) map[string]string {
	if v, ok := params[key]; ok && v != nil {
		if m, ok := v.(map[string]any); ok {
			result := make(map[string]string, len(m))
			for k, val := range m {
				if s, ok := val.(string); ok {
					result[k] = s
				}
			}
			return result
		}
		// Try direct map[string]string
		if m, ok := v.(map[string]string); ok {
			return m
		}
	}
	return defaultValue
}

// marshalToBytes converts any value to JSON bytes
func marshalToBytes(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	switch val := v.(type) {
	case []byte:
		return val, nil
	case string:
		return []byte(val), nil
	default:
		return json.Marshal(v)
	}
}
