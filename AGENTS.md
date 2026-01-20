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

## Architecture

```
                              gurl
+-----------------------------------------------------------------+
|                                                                 |
|  +-------------+    +-------------+    +---------------------+  |
|  |   CLI Mode  |    |  MCP Mode   |    |   Shared Core       |  |
|  |             |    |             |    |                     |  |
|  | - Commands  |    | - Server    |    | - HTTP Client       |  |
|  | - Flags     |    | - Tools     |    | - Response Handler  |  |
|  | - Output    |    | - Cache     |    | - Truncation        |  |
|  | - Temp files|    | - Lifecycle |    | - jq Filtering      |  |
|  +-------------+    +-------------+    +---------------------+  |
|                                                                 |
+-----------------------------------------------------------------+
```

---

## Package Structure

```
gurl/
├── cmd/gurl/                 # Main CLI entry point
│   └── main.go
├── internal/
│   ├── cli/                  # CLI commands and flags
│   │   ├── root.go           # Root command
│   │   ├── request.go        # GET/POST/etc commands
│   │   ├── run.go            # Run from YAML file
│   │   ├── mcp.go            # MCP serve command
│   │   ├── version.go        # Version command
│   │   ├── flags.go          # Shared flag definitions
│   │   ├── tempfile.go       # Temp file handling for large responses
│   │   └── exitcodes.go      # Exit code constants
│   ├── http/                 # HTTP client implementation
│   │   ├── client.go         # HTTP client with options
│   │   ├── request.go        # Request builder
│   │   └── response.go       # Response wrapper
│   ├── mcp/                  # MCP server implementation
│   │   ├── server.go         # MCP server setup & lifecycle
│   │   └── tools/
│   │       ├── registry.go   # Tool registry
│   │       ├── http_request.go   # http.request tool
│   │       └── http_continue.go  # http.continue tool
│   ├── cache/                # In-memory response cache
│   │   └── memory.go         # LRU cache with TTL
│   ├── truncate/             # Content-aware truncation
│   │   ├── truncate.go       # Interface and router
│   │   ├── json.go           # JSON smart truncation
│   │   ├── html.go           # HTML extraction
│   │   ├── text.go           # Text line-aware truncation
│   │   ├── csv.go            # CSV header + rows
│   │   ├── xml.go            # XML structure truncation
│   │   └── binary.go         # Binary metadata only
│   ├── jq/                   # jq expression evaluation
│   │   └── jq.go             # gojq wrapper
│   ├── config/               # Configuration handling
│   │   ├── config.go         # Global config
│   │   └── request.go        # YAML request definitions
│   └── output/               # Output formatting
│       ├── formatter.go      # Formatter interface
│       ├── json.go           # JSON output (default)
│       ├── raw.go            # Raw body output
│       └── quiet.go          # Quiet mode (errors only)
├── examples/                 # Example request definitions
│   └── request.yaml
└── test/                     # Test utilities
    ├── integration/
    └── e2e/
```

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

# Using Makefile
make build           # Build binary
make build-all       # Build for all platforms
make install         # Install globally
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

# Using Makefile
make test            # Run all tests
make test-coverage   # Run with coverage report
make test-race       # Run with race detection
make bench           # Run benchmarks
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

# Using Makefile
make lint            # Run all linters
```

---

## Code Style Guidelines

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

    "github.com/opencode-mit/gurl/internal/config"
    "github.com/opencode-mit/gurl/internal/output"
)
```

### Naming Conventions

- **Packages**: Short, lowercase, single-word names (`http`, `config`, `mcp`)
- **Files**: Lowercase with underscores (`http_client.go`, `mcp_server.go`)
- **Exported functions/types**: PascalCase (`NewClient`, `RequestConfig`)
- **Unexported functions/types**: camelCase (`parseHeaders`, `buildRequest`)
- **Constants**: PascalCase for exported, camelCase for unexported
- **Interfaces**: Use `-er` suffix when possible (`Reader`, `Handler`, `Truncator`)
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
// Use meaningful struct field names with JSON/YAML tags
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

### Response Schema

All responses follow a deterministic schema for agent consumption:

```go
type Response struct {
    Request   RequestMeta   `json:"request"`
    Response  ResponseMeta  `json:"response"`
    TimingMS  int64         `json:"timing_ms"`
    Error     *ErrorMeta    `json:"error,omitempty"`
    Size      SizeMeta      `json:"size"`
}

type SizeMeta struct {
    BodyBytes        int    `json:"body_bytes"`
    OriginalBytes    int    `json:"original_bytes"`
    Truncated        bool   `json:"truncated"`
    Strategy         string `json:"strategy,omitempty"`      // json_smart, html_extract, etc.
    ResponseID       string `json:"response_id,omitempty"`   // MCP mode: cache ID
    FullResponsePath string `json:"full_response_path,omitempty"` // CLI mode: temp file
}
```

### Truncation System

Content-aware truncation strategies:

| Content Type | Strategy | Description |
|-------------|----------|-------------|
| `application/json` | `json_smart` | Preserves structure, limits arrays, marks truncation points |
| `text/html` | `html_extract` | Extracts title, main text, links |
| `text/csv` | `csv_extract` | Keeps header + first N rows |
| `text/xml`, `application/xml` | `xml_smart` | Preserves structure, truncates content |
| `text/*` | `text_lines` | Line-aware truncation |
| Binary/Other | `binary_meta` | Returns metadata only (size, hash, mime type) |

### MCP Tools

Two primary tools:

1. **`http.request`** - Make HTTP requests with smart truncation
   - Input: `url`, `method`, `headers`, `body`, `timeout_ms`, `max_size`, `extract`
   - Returns: Response with truncation metadata and optional `response_id`

2. **`http.continue`** - Get more data from cached response
   - Input: `response_id`, `action`, `chunk_size`, `offset`, `extract`
   - Actions: `next_chunk`, `extract`, `range`, `schema`, `keys`

### CLI Exit Codes

```go
const (
    ExitSuccess       = 0   // Success
    ExitGeneralError  = 1   // General error
    ExitInvalidArgs   = 2   // Invalid arguments
    ExitNetworkError  = 3   // Network error (DNS, connection refused)
    ExitTimeout       = 4   // Request timeout
    ExitTLSError      = 5   // TLS/SSL error
    ExitHTTP4xx       = 10  // HTTP 4xx response
    ExitHTTP5xx       = 11  // HTTP 5xx response
)
```

---

## Configuration Defaults

| Setting | Default | Description |
|---------|---------|-------------|
| `max_size` | 50KB | Response truncation threshold |
| `timeout` | 60s | Total request timeout |
| `connect_timeout` | 10s | Connection timeout |
| `read_timeout` | 30s | Read timeout |
| `max_redirects` | 10 | Redirect limit |
| `retry` | 0 | Retry count |
| Cache TTL | 5 min | MCP response cache lifetime |
| Cache size | 100MB | MCP max cache memory |
| Cache entries | 100 | MCP max cached responses |
| Idle timeout | 30 min | MCP server idle shutdown |

---

## Common Tasks

### Adding a New CLI Command

1. Create file in `internal/cli/` (e.g., `cmd_newfeature.go`)
2. Define command with Cobra
3. Register in `root.go`
4. Add tests in `cmd_newfeature_test.go`

### Adding a New MCP Tool

1. Create tool handler in `internal/mcp/tools/` (e.g., `new_tool.go`)
2. Define `ToolDefinition` with input/output schemas
3. Implement `Handler` interface with `Handle(ctx, params)` method
4. Register in `registry.go`
5. Add integration tests

### Adding a New Truncator

1. Create file in `internal/truncate/` (e.g., `newformat.go`)
2. Implement `Truncator` interface with `Truncate(data, maxSize)` method
3. Add content type routing in `GetTruncator()` in `truncate.go`
4. Add tests in `truncate_test.go`

---

## Dependencies

Prefer standard library when possible. Key dependencies:

```go
require (
    github.com/spf13/cobra v1.8.0       // CLI framework
    github.com/itchyny/gojq v0.12.14    // jq filtering
    golang.org/x/net v0.21.0            // HTML parsing
    golang.org/x/time v0.14.0           // Rate limiting
    gopkg.in/yaml.v3 v3.0.1             // YAML parsing
)
```

---

## Safety Boundaries

### Timeouts (Prevent Hanging)

- All requests have bounded timeouts
- Connect timeout: 10s (prevents DNS/connection hangs)
- Read timeout: 30s (prevents slow response hangs)
- Total timeout: 60s (hard ceiling)
- MCP max timeout: 5 minutes

### Size Limits (Prevent Context Overflow)

- Default max response size: 50KB (safe for LLM contexts)
- Min allowed: 100 bytes
- Max allowed: 10MB (hard ceiling)
- Large responses are truncated with continuation support

### MCP Lifecycle (Prevent Resource Leaks)

- Idle timeout: 30 minutes (auto-shutdown on inactivity)
- Cache cleanup: 1 minute interval
- Cache TTL: 5 minutes per response
- Max cache size: 100MB total, 100 entries

---

## Resources

- [Effective Go](https://go.dev/doc/effective_go)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Model Context Protocol](https://modelcontextprotocol.io/)
- [Cobra CLI Framework](https://github.com/spf13/cobra)
- [gojq Documentation](https://github.com/itchyny/gojq)
