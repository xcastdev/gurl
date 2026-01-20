package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func TestDefaultServerConfig(t *testing.T) {
	config := DefaultServerConfig()

	if config.IdleTimeout != 30*time.Minute {
		t.Errorf("IdleTimeout = %v, want %v", config.IdleTimeout, 30*time.Minute)
	}
	if config.MaxCacheSize != 100*1024*1024 {
		t.Errorf("MaxCacheSize = %d, want %d", config.MaxCacheSize, 100*1024*1024)
	}
	if config.MaxCacheEntries != 100 {
		t.Errorf("MaxCacheEntries = %d, want %d", config.MaxCacheEntries, 100)
	}
	if config.CacheTTL != 5*time.Minute {
		t.Errorf("CacheTTL = %v, want %v", config.CacheTTL, 5*time.Minute)
	}
	if config.DefaultMaxSize != 50*1024 {
		t.Errorf("DefaultMaxSize = %d, want %d", config.DefaultMaxSize, 50*1024)
	}
	if config.MaxTimeout != 5*time.Minute {
		t.Errorf("MaxTimeout = %v, want %v", config.MaxTimeout, 5*time.Minute)
	}
}

func TestNewServer(t *testing.T) {
	config := DefaultServerConfig()
	server := NewServer(config)

	if server == nil {
		t.Fatal("NewServer returned nil")
	}
	if server.cache == nil {
		t.Error("cache is nil")
	}
	if server.config.IdleTimeout != config.IdleTimeout {
		t.Errorf("config.IdleTimeout = %v, want %v", server.config.IdleTimeout, config.IdleTimeout)
	}
	if server.done == nil {
		t.Error("done channel is nil")
	}
}

func TestHandleInitialize(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	request := jsonrpcRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
	}

	reqBytes, _ := json.Marshal(request)
	response := server.handleMessage(reqBytes)

	var resp jsonrpcResponse
	if err := json.Unmarshal(response, &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.JSONRPC != "2.0" {
		t.Errorf("JSONRPC = %v, want 2.0", resp.JSONRPC)
	}
	// ID may be float64 when unmarshaled from JSON
	if id, ok := resp.ID.(float64); !ok || id != 1 {
		t.Errorf("ID = %v (type %T), want 1", resp.ID, resp.ID)
	}
	if resp.Error != nil {
		t.Errorf("Error = %v, want nil", resp.Error)
	}
	if resp.Result == nil {
		t.Fatal("Result is nil")
	}

	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatal("Result is not a map")
	}

	if result["protocolVersion"] != "2024-11-05" {
		t.Errorf("protocolVersion = %v, want 2024-11-05", result["protocolVersion"])
	}

	serverInfo, ok := result["serverInfo"].(map[string]any)
	if !ok {
		t.Fatal("serverInfo is not a map")
	}
	if serverInfo["name"] != "gurl" {
		t.Errorf("serverInfo.name = %v, want gurl", serverInfo["name"])
	}
}

func TestHandleToolsList(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	request := jsonrpcRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	}

	reqBytes, _ := json.Marshal(request)
	response := server.handleMessage(reqBytes)

	var resp jsonrpcResponse
	if err := json.Unmarshal(response, &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.Error != nil {
		t.Errorf("Error = %v, want nil", resp.Error)
	}
	if resp.Result == nil {
		t.Fatal("Result is nil")
	}

	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatal("Result is not a map")
	}

	if _, ok := result["tools"]; !ok {
		t.Error("Result does not contain 'tools' key")
	}
}

func TestHandleToolsCall(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	request := jsonrpcRequest{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "tools/call",
		Params: map[string]any{
			"name": "http.request",
			"arguments": map[string]any{
				"url": "https://example.com",
			},
		},
	}

	reqBytes, _ := json.Marshal(request)
	response := server.handleMessage(reqBytes)

	var resp jsonrpcResponse
	if err := json.Unmarshal(response, &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	// Tool execution is now implemented, may succeed or fail with network error
	// We accept both outcomes since we can't guarantee network connectivity in tests
	if resp.Error != nil {
		// If there's an error, it should be a tool execution error (network), not "not found"
		if resp.Error.Code == -32601 {
			t.Errorf("Unexpected 'tool not found' error: %v", resp.Error)
		}
		// Network errors are acceptable in tests
	} else {
		// Success is also acceptable if network is available
		if resp.Result == nil {
			t.Error("Expected result when no error")
		}
	}
}

func TestHandleUnknownMethod(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	request := jsonrpcRequest{
		JSONRPC: "2.0",
		ID:      4,
		Method:  "unknown/method",
	}

	reqBytes, _ := json.Marshal(request)
	response := server.handleMessage(reqBytes)

	var resp jsonrpcResponse
	if err := json.Unmarshal(response, &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.Error == nil {
		t.Fatal("Expected error for unknown method")
	}
	if resp.Error.Code != -32601 {
		t.Errorf("Error.Code = %d, want -32601", resp.Error.Code)
	}
	if resp.Error.Message != "Method not found" {
		t.Errorf("Error.Message = %v, want 'Method not found'", resp.Error.Message)
	}
}

func TestHandleInvalidJSON(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	invalidJSON := []byte("{invalid json")
	response := server.handleMessage(invalidJSON)

	var resp jsonrpcResponse
	if err := json.Unmarshal(response, &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.Error == nil {
		t.Fatal("Expected error for invalid JSON")
	}
	if resp.Error.Code != -32700 {
		t.Errorf("Error.Code = %d, want -32700", resp.Error.Code)
	}
	if resp.Error.Message != "Parse error" {
		t.Errorf("Error.Message = %v, want 'Parse error'", resp.Error.Message)
	}
}

func TestTouchActivity(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	initialTime := server.lastActivity

	// Sleep briefly to ensure time difference
	time.Sleep(10 * time.Millisecond)

	server.touchActivity()

	if !server.lastActivity.After(initialTime) {
		t.Error("lastActivity was not updated")
	}
}

func TestIdleMonitor(t *testing.T) {
	// Use short timeout for testing
	config := DefaultServerConfig()
	config.IdleTimeout = 100 * time.Millisecond

	server := NewServer(config)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start idle monitor
	go server.idleMonitor(ctx)

	// Wait for idle timeout
	time.Sleep(200 * time.Millisecond)

	// Check that done channel is closed
	select {
	case <-server.done:
		// Success - idle timeout triggered
	case <-time.After(100 * time.Millisecond):
		t.Error("idle monitor did not trigger shutdown")
	}
}

func TestIdleMonitorWithActivity(t *testing.T) {
	// Use short timeout for testing
	config := DefaultServerConfig()
	config.IdleTimeout = 100 * time.Millisecond

	server := NewServer(config)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start idle monitor
	go server.idleMonitor(ctx)

	// Keep touching activity
	for i := 0; i < 5; i++ {
		time.Sleep(50 * time.Millisecond)
		server.touchActivity()
	}

	// Check that done channel is not closed
	select {
	case <-server.done:
		t.Error("idle monitor triggered shutdown despite activity")
	default:
		// Success - still active
	}

	cancel()
}

func TestRunWithContextCancellation(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	ctx, cancel := context.WithCancel(context.Background())

	stdin := strings.NewReader("")
	stdout := &bytes.Buffer{}

	// Cancel immediately
	cancel()

	err := server.Run(ctx, stdin, stdout)

	if err != context.Canceled {
		t.Errorf("Run() error = %v, want %v", err, context.Canceled)
	}
}

func TestRunWithStdinClosed(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	ctx := context.Background()

	// Empty stdin - will close immediately
	stdin := strings.NewReader("")
	stdout := &bytes.Buffer{}

	err := server.Run(ctx, stdin, stdout)

	if err != nil {
		t.Errorf("Run() error = %v, want nil (clean shutdown)", err)
	}
}

func TestRunWithMessages(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	// Create stdin with initialize request
	request := jsonrpcRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
	}
	reqBytes, _ := json.Marshal(request)
	stdin := strings.NewReader(string(reqBytes) + "\n")

	stdout := &bytes.Buffer{}

	// Run server in goroutine
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Run(ctx, stdin, stdout)
	}()

	// Wait for completion or timeout
	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("Run() error = %v, want nil", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Error("Run() did not complete in time")
	}

	// Check that response was written
	if stdout.Len() == 0 {
		t.Error("no response written to stdout")
	}

	// Verify response is valid JSON-RPC
	var resp jsonrpcResponse
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &resp); err != nil {
		t.Errorf("failed to parse response: %v", err)
	}

	// ID may be float64 when unmarshaled from JSON
	if id, ok := resp.ID.(float64); !ok || id != 1 {
		t.Errorf("response ID = %v (type %T), want 1", resp.ID, resp.ID)
	}
	if resp.Error != nil {
		t.Errorf("response Error = %v, want nil", resp.Error)
	}
}

func TestRunWithIdleShutdown(t *testing.T) {
	// Use very short timeout for testing
	config := DefaultServerConfig()
	config.IdleTimeout = 100 * time.Millisecond

	server := NewServer(config)

	ctx := context.Background()

	// stdin that doesn't close but has no data
	r, w := io.Pipe()
	defer w.Close()

	stdout := &bytes.Buffer{}

	// Run server in goroutine
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Run(ctx, r, stdout)
	}()

	// Wait for idle shutdown
	select {
	case err := <-errCh:
		if err == nil {
			t.Error("expected idle timeout error")
		}
		if !strings.Contains(err.Error(), "idle timeout") {
			t.Errorf("error = %v, want idle timeout error", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Error("server did not shut down due to idle timeout")
	}
}

func TestSuccessResponse(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	result := map[string]any{"test": "value"}
	response := server.successResponse(123, result)

	var resp jsonrpcResponse
	if err := json.Unmarshal(response, &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.JSONRPC != "2.0" {
		t.Errorf("JSONRPC = %v, want 2.0", resp.JSONRPC)
	}
	// ID may be float64 when unmarshaled from JSON
	if id, ok := resp.ID.(float64); !ok || id != 123 {
		t.Errorf("ID = %v (type %T), want 123", resp.ID, resp.ID)
	}
	if resp.Error != nil {
		t.Errorf("Error = %v, want nil", resp.Error)
	}

	resultMap, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatal("Result is not a map")
	}
	if resultMap["test"] != "value" {
		t.Errorf("Result.test = %v, want 'value'", resultMap["test"])
	}
}

func TestErrorResponse(t *testing.T) {
	server := NewServer(DefaultServerConfig())

	response := server.errorResponse(456, -32600, "Invalid Request", "test data")

	var resp jsonrpcResponse
	if err := json.Unmarshal(response, &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.JSONRPC != "2.0" {
		t.Errorf("JSONRPC = %v, want 2.0", resp.JSONRPC)
	}
	// ID may be float64 when unmarshaled from JSON
	if id, ok := resp.ID.(float64); !ok || id != 456 {
		t.Errorf("ID = %v (type %T), want 456", resp.ID, resp.ID)
	}
	if resp.Result != nil {
		t.Errorf("Result = %v, want nil", resp.Result)
	}
	if resp.Error == nil {
		t.Fatal("Error is nil")
	}
	if resp.Error.Code != -32600 {
		t.Errorf("Error.Code = %d, want -32600", resp.Error.Code)
	}
	if resp.Error.Message != "Invalid Request" {
		t.Errorf("Error.Message = %v, want 'Invalid Request'", resp.Error.Message)
	}
	if resp.Error.Data != "test data" {
		t.Errorf("Error.Data = %v, want 'test data'", resp.Error.Data)
	}
}
