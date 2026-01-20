# AGENTS.md - gurl

This document provides guidelines for AI coding agents working on the gurl codebase.

gurl is a modern, Go-based alternative to curl designed for automation, structured output,
and agentic workflows. It supports Model Context Protocol (MCP) for AI agent integration.

---

## Project Overview

- **Language**: Go (Golang)
- **Type**: CLI tool / MCP server
- **Philosophy**: Humans first, agents always. Explicit > implicit. Deterministic > clever. Safe defaults.

---

## Build Commands

```bash
# Build the binary
go build -o gurl ./cmd/gurl

# Build with version info
go build -ldflags "-X main.version=$(git describe --tags)" -o gurl ./cmd/gurl

# Install globally
go install ./cmd/gurl

# Cross-compile examples
GOOS=linux GOARCH=amd64 go build -o gurl-linux-amd64 ./cmd/gurl
GOOS=darwin GOARCH=arm64 go build -o gurl-darwin-arm64 ./cmd/gurl
GOOS=windows GOARCH=amd64 go build -o gurl-windows-amd64.exe ./cmd/gurl
```

---

## Test Commands

```bash
# Run all tests
go test ./...

# Run tests with verbose output
go test -v ./...

# Run a single test by name
go test -v -run TestFunctionName ./path/to/package

# Run tests in a specific package
go test -v ./internal/http

# Run tests with race detection
go test -race ./...

# Run tests with coverage
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Run benchmarks
go test -bench=. ./...
go test -bench=BenchmarkName -benchmem ./path/to/package

# Run short tests only (skip integration tests)
go test -short ./...
```

---

## Lint Commands

```bash
# Format code
go fmt ./...
gofmt -s -w .

# Organize imports
goimports -w .

# Vet for common mistakes
go vet ./...

# Run golangci-lint (recommended)
golangci-lint run
golangci-lint run --fix

# Run specific linters
golangci-lint run --enable=gocritic,gosec,misspell
```

---

## Code Style Guidelines

### File Organization

```
gurl/
├── cmd/gurl/           # Main CLI entry point
├── internal/           # Private application code
│   ├── cli/            # CLI commands and flags
│   ├── http/           # HTTP client implementation
│   ├── mcp/            # MCP server implementation
│   ├── config/         # Configuration handling
│   └── output/         # Output formatting
├── pkg/                # Public libraries (if any)
├── test/               # Test utilities and mocks
└── docs/               # Documentation
```

### Imports

Organize imports in three groups, separated by blank lines:
1. Standard library
2. External dependencies
3. Internal packages

```go
import (
    "context"
    "fmt"
    "net/http"

    "github.com/spf13/cobra"
    "gopkg.in/yaml.v3"

    "github.com/yourorg/gurl/internal/config"
    "github.com/yourorg/gurl/internal/output"
)
```

### Naming Conventions

- **Packages**: Short, lowercase, single-word names (`http`, `config`, `mcp`)
- **Files**: Lowercase with underscores (`http_client.go`, `mcp_server.go`)
- **Exported functions/types**: PascalCase (`NewClient`, `RequestConfig`)
- **Unexported functions/types**: camelCase (`parseHeaders`, `buildRequest`)
- **Constants**: PascalCase for exported, camelCase for unexported
- **Interfaces**: Use `-er` suffix when possible (`Reader`, `Handler`)
- **Errors**: Prefix with `Err` (`ErrTimeout`, `ErrInvalidURL`)

### Error Handling

```go
// Use error wrapping with context
if err != nil {
    return fmt.Errorf("failed to send request: %w", err)
}

// Define sentinel errors for specific conditions
var (
    ErrTimeout     = errors.New("request timeout")
    ErrInvalidURL  = errors.New("invalid URL")
)

// Use errors.Is and errors.As for error checking
if errors.Is(err, ErrTimeout) {
    // handle timeout
}
```

### Types and Structs

```go
// Use meaningful struct field names
type Request struct {
    Method  string            `json:"method" yaml:"method"`
    URL     string            `json:"url" yaml:"url"`
    Headers map[string]string `json:"headers,omitempty" yaml:"headers,omitempty"`
    Body    any               `json:"body,omitempty" yaml:"body,omitempty"`
}

// Constructor functions return pointer for structs
func NewRequest(method, url string) *Request {
    return &Request{
        Method:  method,
        URL:     url,
        Headers: make(map[string]string),
    }
}
```

### Context Usage

```go
// Always accept context as first parameter
func (c *Client) Do(ctx context.Context, req *Request) (*Response, error) {
    // Use context for cancellation and timeouts
    req, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
    if err != nil {
        return nil, fmt.Errorf("creating request: %w", err)
    }
    // ...
}
```

### Testing

```go
// Use table-driven tests
func TestParseURL(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        want    *URL
        wantErr bool
    }{
        {
            name:  "valid URL",
            input: "https://example.com",
            want:  &URL{Scheme: "https", Host: "example.com"},
        },
        {
            name:    "invalid URL",
            input:   "not-a-url",
            wantErr: true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := ParseURL(tt.input)
            if (err != nil) != tt.wantErr {
                t.Errorf("ParseURL() error = %v, wantErr %v", err, tt.wantErr)
                return
            }
            if !reflect.DeepEqual(got, tt.want) {
                t.Errorf("ParseURL() = %v, want %v", got, tt.want)
            }
        })
    }
}
```

---

## Project-Specific Guidelines

### Output Formatting

- Default output is structured JSON
- Use deterministic schemas for agent consumption
- Include request metadata, response data, and timing

### MCP Implementation

- Follow the Model Context Protocol specification
- Define strict input schemas for all tools
- Enforce safety limits (timeouts, size limits, allowlists)
- Return typed, predictable outputs

### CLI Design

- Use Cobra for command structure
- Provide both long and short flags
- Support stdin for request bodies
- Use deterministic exit codes

### Exit Codes

```
0  - Success
1  - General error
2  - Invalid arguments
3  - Network error
4  - Timeout
5  - TLS error
10 - HTTP 4xx response
11 - HTTP 5xx response
```

---

## Common Tasks

### Adding a New CLI Command

1. Create file in `internal/cli/` (e.g., `cmd_newfeature.go`)
2. Define command with Cobra
3. Register in root command
4. Add tests in `cmd_newfeature_test.go`

### Adding a New MCP Tool

1. Create tool definition in `internal/mcp/tools/`
2. Define input/output schemas
3. Implement handler with proper error handling
4. Register in MCP server
5. Add integration tests

---

## Dependencies

Prefer standard library when possible. Key dependencies:
- `github.com/spf13/cobra` - CLI framework
- `gopkg.in/yaml.v3` - YAML parsing
- MCP Go SDK (when available)

---

## Resources

- [Effective Go](https://go.dev/doc/effective_go)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Model Context Protocol](https://modelcontextprotocol.io/)
