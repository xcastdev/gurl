# gurl

gurl is a modern, Go-based alternative to curl, designed for automation, structured output, and agentic workflows.

It behaves like curl for humans, but is built agent-first: predictable output, composable requests, and native support for Model Context Protocol (MCP) so AI agents can safely and reliably use HTTP as a tool.

---

## Why gurl?

curl is powerful, but it's optimized for humans and shell pipelines.

gurl is optimized for:
- **AI agents & MCP** - Native MCP server mode with typed tools
- **Structured, machine-readable output** - JSON-first with deterministic schemas
- **Never hangs** - Smart timeouts prevent blocking agent workflows
- **Never overflows context** - Content-aware response truncation with continuation support
- **Composable request definitions** - YAML files with environment variable expansion
- **Fast, single-binary Go tooling** - Easy deployment, no dependencies

Think: curl + httpx + MCP + safety boundaries, without the chaos.

---

## Features

### Core HTTP
- HTTP/HTTPS requests (GET, POST, PUT, PATCH, DELETE, HEAD)
- Headers, query params, cookies
- JSON, form, raw body support
- Automatic redirect handling (configurable)
- TLS verification (with insecure option)
- Smart timeouts (connect, read, total)
- Retry with exponential backoff
- Rate limiting support

### Structured Output
- JSON-first output (no scraping stdout)
- Deterministic response schemas
- Response metadata (status, headers, timing)
- Optional raw/pretty/quiet modes
- jq filtering support

### Smart Truncation
- Content-aware truncation for large responses
- Never exceeds configured size limits (default 50KB)
- Strategies per content type:
  - **JSON**: Preserves structure, limits arrays, marks truncation points
  - **HTML**: Extracts title, main text, links
  - **CSV**: Keeps header + first N rows
  - **XML**: Preserves structure, truncates content
  - **Text**: Line-aware truncation
  - **Binary**: Returns metadata only (size, hash, mime type)
- Full response available via temp file (CLI) or cache (MCP)

### MCP Mode (Model Context Protocol)
- Run gurl as an MCP server for AI agents
- **`http.request`** tool - Make requests with smart truncation
- **`http.continue`** tool - Get more data from cached responses
- Strict input schemas with validation
- Response caching with TTL
- Safety boundaries (timeouts, size limits)
- Auto-shutdown on idle (30 min default)

### Automation-Friendly
- YAML request definitions with env var expansion
- Deterministic exit codes for scripting
- Configurable via flags, files, or stdin
- Designed to be embedded or wrapped

---

## Installation

### From source

```sh
go install github.com/xcastdev/gurl/cmd/gurl@latest
```

### Build locally

```sh
git clone https://github.com/xcastdev/gurl
cd gurl
make build
```

### Cross-platform builds

```sh
make build-all  # Builds for Linux, macOS, and Windows (amd64/arm64)
```

---

## MCP Server Installation

To use gurl as an MCP server with AI coding assistants, you need to configure your tool to connect to gurl's MCP server.

### Prerequisites

First, install gurl using one of the methods above. Ensure the `gurl` binary is in your `$PATH` or note its full path.

### Claude Desktop (Claude Code)

Add gurl to your Claude Desktop configuration file:

**macOS**: `~/Library/Application Support/Claude/claude_desktop_config.json`
**Windows**: `%APPDATA%\Claude\claude_desktop_config.json`

```json
{
  "mcpServers": {
    "gurl": {
      "command": "gurl",
      "args": ["mcp", "serve"]
    }
  }
}
```

If `gurl` is not in your PATH, use the full path:

```json
{
  "mcpServers": {
    "gurl": {
      "command": "/full/path/to/gurl",
      "args": ["mcp", "serve"]
    }
  }
}
```

Restart Claude Desktop. You should see `http.request` and `http.continue` tools available.

### OpenCode

Add gurl to your OpenCode configuration file:

**Config location**: `~/.opencode/opencode.jsonc`

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "gurl": {
      "type": "local",
      "command": ["gurl", "mcp", "serve"],
      "enabled": true
    }
  }
}
```

If `gurl` is not in your PATH, use the full path:

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "gurl": {
      "type": "local",
      "command": ["/full/path/to/gurl", "mcp", "serve"],
      "enabled": true
    }
  }
}
```

Restart OpenCode or reload the MCP servers. The HTTP tools will appear as `gurl_http.request` and `gurl_http.continue` in the available tools list.

### VS Code (Continue extension)

If using the [Continue](https://continue.dev/) extension for VS Code:

**Config location**: `~/.continue/config.json` (or workspace `.continue/config.json`)

```json
{
  "mcpServers": [
    {
      "name": "gurl",
      "command": "gurl",
      "args": ["mcp", "serve"]
    }
  ]
}
```

Reload VS Code or restart the Continue extension.

### Verify Installation

Once configured, you can verify gurl is working by asking your AI assistant:

```
Can you make an HTTP request to https://httpbin.org/get using the http.request tool?
```

The assistant should use the `http.request` tool and return structured response data.

### Custom Configuration

You can pass additional flags to the MCP server:

```json
{
  "mcpServers": {
    "gurl": {
      "command": "gurl",
      "args": [
        "mcp", 
        "serve",
        "--idle-timeout", "60m",
        "--max-cache-size", "200MB"
      ]
    }
  }
}
```

**Available MCP flags:**
- `--idle-timeout` - Auto-shutdown after inactivity (default: 30m)
- `--max-cache-size` - Max cache memory (default: 100MB)
- `--max-cache-entries` - Max cached responses (default: 100)
- `--cache-ttl` - Response cache lifetime (default: 5m)

---

## Basic Usage

### Simple GET

```sh
gurl https://api.example.com
```

### With headers

```sh
gurl https://api.example.com \
  -H "Authorization: Bearer TOKEN"
```

### POST JSON

```sh
gurl post https://api.example.com/items \
  --json '{"name":"test"}'
```

### POST form data

```sh
gurl post https://api.example.com/submit \
  --form "name=test" --form "value=123"
```

---

## Command Reference

```
gurl [flags] <url>                    # Default: GET request
gurl get <url> [flags]                # Explicit GET
gurl post <url> [flags]               # POST request  
gurl put <url> [flags]                # PUT request
gurl patch <url> [flags]              # PATCH request
gurl delete <url> [flags]             # DELETE request
gurl head <url> [flags]               # HEAD request
gurl run <file.yaml> [flags]          # Run from definition file
gurl mcp serve [flags]                # Start MCP server
gurl version                          # Version info
```

### Request Flags

```
-X, --method string        HTTP method (default "GET")
-H, --header stringArray   HTTP headers (can be repeated)
-d, --data string          Request body
    --json string          JSON request body (sets Content-Type)
-q, --query stringArray    Query parameters
    --form stringArray     Form data (sets Content-Type)
```

### Output Flags

```
-o, --output string        Write response body to file
    --raw                  Raw output (body only, no JSON wrapper)
    --pretty               Pretty-print JSON output
    --quiet                Suppress all output except errors
```

### Behavior Flags

```
-L, --follow               Follow redirects (default true)
    --max-redirects int    Max redirects to follow (default 10)
-k, --insecure             Skip TLS verification
    --timeout duration     Total request timeout (default 60s)
    --connect-timeout dur  Connection timeout (default 10s)
    --retry int            Number of retries (default 0)
```

### Truncation Flags

```
    --max-size int         Max response size in bytes (default 50000)
    --save-to string       Save full response to file (returns path)
    --extract string       jq expression to extract from response
```

---

## Output Modes

### Default (structured JSON)

```json
{
  "request": {
    "method": "GET",
    "url": "https://api.example.com"
  },
  "response": {
    "status": 200,
    "status_text": "200 OK",
    "headers": { "Content-Type": "application/json" },
    "body": { "key": "value" }
  },
  "timing_ms": 123,
  "size": {
    "body_bytes": 45,
    "original_bytes": 45,
    "truncated": false
  }
}
```

### Truncated response (with continuation support)

```json
{
  "response": {
    "body": {
      "items": [
        { "id": 1, "name": "first" },
        { "id": 2, "name": "second" },
        { "__truncated": true, "__remaining": 998, "__total": 1000 }
      ]
    }
  },
  "size": {
    "body_bytes": 1024,
    "original_bytes": 524288,
    "truncated": true,
    "strategy": "json_smart",
    "response_id": "resp_abc123"
  }
}
```

### Raw (curl-like)

```sh
gurl https://api.example.com --raw
```

### Pretty (formatted JSON)

```sh
gurl https://api.example.com --pretty
```

### With jq extraction

```sh
gurl https://api.example.com --extract '.data[0].name'
```

---

## MCP Mode (Agent Tooling)

Run gurl as an MCP server for AI agent integration:

```sh
gurl mcp serve
```

### Available Tools

#### `http.request`

Make HTTP requests with automatic truncation and caching.

```json
{
  "name": "http.request",
  "arguments": {
    "url": "https://api.example.com/items",
    "method": "GET",
    "headers": { "Authorization": "Bearer TOKEN" },
    "max_size": 50000,
    "timeout_ms": 30000,
    "extract": ".data"
  }
}
```

#### `http.continue`

Get more data from a cached response (after truncation).

```json
{
  "name": "http.continue",
  "arguments": {
    "response_id": "resp_abc123",
    "action": "next_chunk",
    "chunk_size": 50000
  }
}
```

**Actions:**
- `next_chunk` - Get next chunk of data
- `extract` - Apply jq expression to cached response
- `range` - Get specific byte range
- `schema` - Get JSON schema of response
- `keys` - Get all object keys (recursive)

### MCP Configuration

| Setting | Default | Description |
|---------|---------|-------------|
| Idle timeout | 30 min | Auto-shutdown on inactivity |
| Cache TTL | 5 min | Cached response lifetime |
| Cache size | 100MB | Max cache memory |
| Cache entries | 100 | Max cached responses |
| Default max_size | 50KB | Response truncation threshold |
| Max timeout | 5 min | Maximum allowed request timeout |

---

## Request Definitions (YAML)

Define requests declaratively for replay and automation:

```yaml
# request.yaml
method: POST
url: https://api.example.com/items
headers:
  Authorization: Bearer ${TOKEN}
  Content-Type: application/json
query:
  page: "1"
  limit: "10"
body:
  name: example
  tags:
    - test
    - demo
options:
  timeout: 10s
  retry: 3
  follow_redirects: true
  max_size: 100000
  extract: .data
```

Run it:

```sh
TOKEN=secret gurl run request.yaml
```

Perfect for:
- Agent planning and execution
- Request replay and debugging
- CI/CD pipelines
- Auditing and compliance

---

## Exit Codes

```
0   Success
1   General error
2   Invalid arguments
3   Network error (DNS, connection refused)
4   Request timeout
5   TLS/SSL error
10  HTTP 4xx response
11  HTTP 5xx response
```

---

## Safety Boundaries

gurl is designed with safety as a first-class concern for agent workflows:

### Timeouts (Prevent Hanging)
- Connect timeout: 10s (prevents DNS/connection hangs)
- Read timeout: 30s (prevents slow response hangs)
- Total timeout: 60s (hard ceiling for CLI)
- MCP max timeout: 5 minutes

### Size Limits (Prevent Context Overflow)
- Default max response size: 50KB (safe for LLM contexts)
- Configurable from 100 bytes to 10MB
- Content-aware truncation preserves structure
- Full response always available via cache/temp file

### MCP Lifecycle (Prevent Resource Leaks)
- Auto-shutdown after 30 minutes idle
- Cache cleanup every minute
- Response cache TTL: 5 minutes
- Bounded cache size: 100MB, 100 entries

---

## Why Go?

- Single static binary - no dependencies, easy deployment
- Fast startup - <10ms overhead vs raw net/http
- Great HTTP primitives - first-class net/http support
- Easy embedding - use as library or wrap the binary
- Excellent concurrency - perfect for server mode
- Cross-platform - build for any OS/architecture

---

## Philosophy

- **Humans first, agents always** - Works great for both
- **No parsing stdout to understand state** - Structured output by default
- **Explicit > implicit** - Clear flags, predictable behavior
- **Deterministic > clever** - Same input = same output
- **Safe defaults** - Timeouts, limits, and boundaries everywhere

---

## Development

```sh
make build         # Build binary
make test          # Run tests
make test-coverage # Run with coverage
make lint          # Run linters
make clean         # Clean build artifacts
```

See [AGENTS.md](AGENTS.md) for detailed development guidelines.

---

## Roadmap

- [ ] HTTP/2 & HTTP/3 support
- [ ] Request chaining (use response in next request)
- [ ] Response assertions (built-in testing)
- [ ] Auth helpers (OAuth, AWS SigV4, etc.)
- [ ] Plugin hooks
- [ ] OpenAPI integration

---

## License

MIT

---

## Name

**gurl** = Go + curl

Simple, honest, and fast - just like the tool.
