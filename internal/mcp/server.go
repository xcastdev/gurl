// Package mcp provides the Model Context Protocol server implementation.
// It handles MCP JSON-RPC messages, manages response caching, and enforces
// safety boundaries for agent consumption.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/opencode-mit/gurl/internal/cache"
	"github.com/opencode-mit/gurl/internal/http"
	"github.com/opencode-mit/gurl/internal/mcp/tools"
)

// ServerConfig holds configuration for the MCP server.
type ServerConfig struct {
	// IdleTimeout is the duration of inactivity before the server shuts down.
	// Default: 30 minutes
	IdleTimeout time.Duration

	// MaxCacheSize is the maximum total cache size in bytes.
	// Default: 100MB
	MaxCacheSize int64

	// MaxCacheEntries is the maximum number of cached responses.
	// Default: 100
	MaxCacheEntries int

	// CacheTTL is the time-to-live for cached responses.
	// Default: 5 minutes
	CacheTTL time.Duration

	// DefaultMaxSize is the default max response size in bytes.
	// Default: 50KB
	DefaultMaxSize int

	// MaxTimeout is the maximum allowed request timeout.
	// Default: 5 minutes
	MaxTimeout time.Duration
}

// DefaultServerConfig returns the default server configuration.
func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		IdleTimeout:     30 * time.Minute,
		MaxCacheSize:    100 * 1024 * 1024, // 100MB
		MaxCacheEntries: 100,
		CacheTTL:        5 * time.Minute,
		DefaultMaxSize:  50 * 1024, // 50KB
		MaxTimeout:      5 * time.Minute,
	}
}

// Server represents an MCP server instance.
type Server struct {
	cache        *cache.MemoryCache
	config       ServerConfig
	lastActivity time.Time
	mu           sync.Mutex
	done         chan struct{}
	toolRegistry *tools.Registry
}

// NewServer creates a new MCP server with the given configuration.
func NewServer(config ServerConfig) *Server {
	cacheConfig := cache.CacheConfig{
		TTL:        config.CacheTTL,
		MaxSize:    config.MaxCacheSize,
		MaxEntries: config.MaxCacheEntries,
	}

	memCache := cache.NewMemoryCache(cacheConfig)

	// Create HTTP client for tools
	httpClient := http.NewClient(http.DefaultClientOptions())

	// Create tool registry
	registryConfig := tools.RegistryConfig{
		DefaultMaxSize: config.DefaultMaxSize,
		MaxTimeout:     config.MaxTimeout,
	}
	toolRegistry := tools.NewRegistry(memCache, httpClient, registryConfig)

	return &Server{
		cache:        memCache,
		config:       config,
		lastActivity: time.Now(),
		done:         make(chan struct{}),
		toolRegistry: toolRegistry,
	}
}

// Run starts the MCP server, reading JSON-RPC messages from stdin and
// writing responses to stdout. It also starts background goroutines for
// idle monitoring and cache cleanup.
//
// The server will shut down when:
// - The context is canceled
// - stdin is closed (parent process disconnected)
// - The idle timeout is reached
func (s *Server) Run(ctx context.Context, stdin io.Reader, stdout io.Writer) error {
	// Start background goroutines
	go s.idleMonitor(ctx)
	go s.cache.CleanupLoop(ctx)

	// Create a scanner for line-based JSON-RPC messages
	scanner := bufio.NewScanner(stdin)
	// Set a larger buffer for big messages (default 64KB -> 1MB)
	buf := make([]byte, 1024*1024)
	scanner.Buffer(buf, 1024*1024)

	// Channel to receive scanned lines
	lines := make(chan []byte)
	scanErr := make(chan error, 1)

	// Run scanner in goroutine to make it non-blocking
	go func() {
		for scanner.Scan() {
			// Make a copy of the bytes since scanner reuses the buffer
			msg := make([]byte, len(scanner.Bytes()))
			copy(msg, scanner.Bytes())
			lines <- msg
		}
		if err := scanner.Err(); err != nil {
			scanErr <- err
		}
		close(lines)
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.done:
			return fmt.Errorf("server shutdown due to idle timeout")
		case err := <-scanErr:
			return fmt.Errorf("reading stdin: %w", err)
		case msg, ok := <-lines:
			if !ok {
				// stdin closed - parent disconnected
				return nil
			}

			s.touchActivity()

			response := s.handleMessage(msg)

			if _, err := fmt.Fprintln(stdout, string(response)); err != nil {
				return fmt.Errorf("writing response: %w", err)
			}
		}
	}
}

// idleMonitor runs in the background and shuts down the server if no
// activity is detected for the configured idle timeout.
func (s *Server) idleMonitor(ctx context.Context) {
	// Check every minute or every 10th of the idle timeout, whichever is smaller
	checkInterval := 1 * time.Minute
	if s.config.IdleTimeout/10 < checkInterval {
		checkInterval = s.config.IdleTimeout / 10
	}
	if checkInterval < 10*time.Millisecond {
		checkInterval = 10 * time.Millisecond
	}

	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case <-ticker.C:
			s.mu.Lock()
			idle := time.Since(s.lastActivity)
			s.mu.Unlock()

			if idle > s.config.IdleTimeout {
				close(s.done)
				return
			}
		}
	}
}

// touchActivity updates the last activity timestamp.
func (s *Server) touchActivity() {
	s.mu.Lock()
	s.lastActivity = time.Now()
	s.mu.Unlock()
}

// handleMessage processes a JSON-RPC message and returns a response.
func (s *Server) handleMessage(msg []byte) []byte {
	var request jsonrpcRequest
	if err := json.Unmarshal(msg, &request); err != nil {
		return s.errorResponse(nil, -32700, "Parse error", err.Error())
	}

	// Route to appropriate handler based on method
	switch request.Method {
	case "initialize":
		return s.handleInitialize(&request)
	case "tools/list":
		return s.handleToolsList(&request)
	case "tools/call":
		return s.handleToolsCall(&request)
	default:
		return s.errorResponse(request.ID, -32601, "Method not found", fmt.Sprintf("unknown method: %s", request.Method))
	}
}

// handleInitialize responds to the MCP initialize request.
func (s *Server) handleInitialize(req *jsonrpcRequest) []byte {
	result := map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities": map[string]any{
			"tools": map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    "gurl",
			"version": "1.0.0",
		},
	}

	return s.successResponse(req.ID, result)
}

// handleToolsList responds to the tools/list request.
func (s *Server) handleToolsList(req *jsonrpcRequest) []byte {
	// Get tool definitions from registry
	definitions := s.toolRegistry.GetDefinitions()

	// Convert to []any for JSON marshaling
	toolsArray := make([]any, len(definitions))
	for i, def := range definitions {
		toolsArray[i] = def
	}

	result := map[string]any{
		"tools": toolsArray,
	}

	return s.successResponse(req.ID, result)
}

// handleToolsCall responds to the tools/call request.
func (s *Server) handleToolsCall(req *jsonrpcRequest) []byte {
	// Parse parameters
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}

	// Extract params from request
	if req.Params == nil {
		return s.errorResponse(req.ID, -32602, "Invalid params", "params is required")
	}

	paramsBytes, err := json.Marshal(req.Params)
	if err != nil {
		return s.errorResponse(req.ID, -32602, "Invalid params", err.Error())
	}

	if err := json.Unmarshal(paramsBytes, &params); err != nil {
		return s.errorResponse(req.ID, -32602, "Invalid params", err.Error())
	}

	if params.Name == "" {
		return s.errorResponse(req.ID, -32602, "Invalid params", "tool name is required")
	}

	// Get handler for tool
	handler, err := s.toolRegistry.GetHandler(params.Name)
	if err != nil {
		return s.errorResponse(req.ID, -32601, "Tool not found", err.Error())
	}

	// Execute tool
	ctx := context.Background()
	result, err := handler.Handle(ctx, params.Arguments)
	if err != nil {
		return s.errorResponse(req.ID, -32603, "Tool execution failed", err.Error())
	}

	// Wrap result in MCP tool response format
	toolResult := map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": formatToolResult(result),
			},
		},
	}

	return s.successResponse(req.ID, toolResult)
}

// formatToolResult formats the tool result for MCP response
func formatToolResult(result any) string {
	// Try to format as pretty JSON
	jsonBytes, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		// Fallback to default formatting
		return fmt.Sprintf("%v", result)
	}
	return string(jsonBytes)
}

// jsonrpcRequest represents a JSON-RPC 2.0 request.
type jsonrpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// jsonrpcResponse represents a JSON-RPC 2.0 response.
type jsonrpcResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    any    `json:"data,omitempty"`
	} `json:"error,omitempty"`
}

// successResponse creates a JSON-RPC success response.
func (s *Server) successResponse(id any, result any) []byte {
	resp := jsonrpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}

	data, _ := json.Marshal(resp)
	return data
}

// errorResponse creates a JSON-RPC error response.
func (s *Server) errorResponse(id any, code int, message string, data any) []byte {
	resp := jsonrpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    any    `json:"data,omitempty"`
		}{
			Code:    code,
			Message: message,
			Data:    data,
		},
	}

	respData, _ := json.Marshal(resp)
	return respData
}
