# gurl

gurl is a modern, Go-based alternative to curl, designed for automation, structured output, and agentic workflows.

It behaves like curl for humans, but is built agent-first: predictable output, composable requests, and native support for Model Context Protocol (MCP) so AI agents can safely and reliably use HTTP as a tool.

---

## Why gurl?

curl is powerful, but it's optimized for humans and shell pipelines.

gurl is optimized for:
- 🤖 AI agents & MCP
- 🧠 Structured, machine-readable output
- ⚙️ Composable request definitions
- 🔍 Introspection & replay
- 🚀 Fast, single-binary Go tooling

Think: curl + httpx + MCP + scripting hooks, without the chaos.

---

## Features

### Core
- HTTP/HTTPS requests (GET, POST, PUT, PATCH, DELETE, etc.)
- Headers, query params, cookies
- JSON, form, raw body support
- Redirect handling
- TLS / proxy support
- Timeouts & retries

### Structured Output
- JSON-first output (no scraping stdout)
- Optional raw / pretty / minimal modes
- Response metadata (status, headers, timing)
- Deterministic schemas for agent consumption

### MCP (Model Context Protocol)
- Run gurl as an MCP server
- Expose HTTP as a tool to agents
- Typed inputs & outputs
- Safe request boundaries (timeouts, size limits, allowlists)

### Automation-Friendly
- Configurable via flags, files, or stdin
- Replayable requests
- Deterministic exit codes
- Designed to be embedded or wrapped

---

## Installation

### From source

```sh
go install github.com/yourorg/gurl@latest
```

### Build locally

```sh
git clone https://github.com/yourorg/gurl
cd gurl
go build -o gurl
```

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
gurl https://api.example.com/items \
  -X POST \
  -H "Content-Type: application/json" \
  -d '{"name":"test"}'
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
    "headers": { "...": "..." },
    "body": { "key": "value" }
  },
  "timing_ms": 123
}
```

### Raw (curl-like)

```sh
gurl https://api.example.com --raw
```

### Pretty

```sh
gurl https://api.example.com --pretty
```

---

## MCP Mode (Agent Tooling)

Run gurl as an MCP server:

```sh
gurl mcp serve
```

Expose tools like:
- `http.get`
- `http.post`
- `http.request`

Each tool:
- Has a strict input schema
- Produces deterministic output
- Enforces safety limits

This allows agents to:
- Call APIs
- Inspect responses
- Chain requests
- Debug failures
- Replay interactions

All without scraping logs or guessing formats.

---

## Request Definitions

You can define requests declaratively:

```yaml
method: POST
url: https://api.example.com/items
headers:
  Authorization: Bearer ${TOKEN}
body:
  name: example
```

Run it:

```sh
gurl run request.yaml
```

Perfect for:
- Agent planning
- Replay
- CI
- Auditing

---

## Why Go?
- Single static binary
- Fast startup
- Easy embedding
- Great HTTP + concurrency primitives
- Ideal for infra and agent tooling

---

## Philosophy
- Humans first, agents always
- No parsing stdout to understand state
- Explicit > implicit
- Deterministic > clever
- Safe defaults

---

## Roadmap
- [ ] HTTP/2 & HTTP/3
- [ ] Request chaining
- [ ] Response assertions
- [ ] Built-in auth helpers (OAuth, AWS SigV4, etc.)
- [ ] Plugin hooks
- [ ] WASM scripting
- [ ] Full MCP spec coverage

---

## License

MIT

---

## Name

**gurl** = Go + curl

Simple, honest, and fast — just like the tool.
