# internal/jq

JSON query functionality for gurl using jq expressions.

## Overview

This package provides a simple API for applying [jq](https://jqlang.github.io/jq/) expressions to JSON data. It's used by both the CLI (`--extract` flag) and MCP server (`extract` parameter and action).

## API

### `Apply(data []byte, expression string) (any, error)`

Applies a jq expression to JSON data and returns the result.

**Parameters:**
- `data`: JSON bytes to query
- `expression`: jq expression string

**Returns:**
- `nil` for zero results
- Single value for one result
- `[]any` for multiple results

**Errors:**
- Invalid JSON input
- Invalid jq expression
- jq execution errors

## Examples

```go
import "github.com/opencode-mit/gurl/internal/jq"

// Extract single field
data := []byte(`{"name": "gurl", "version": "1.0"}`)
result, err := jq.Apply(data, `.name`)
// result: "gurl"

// Extract multiple values
data := []byte(`[{"id": 1}, {"id": 2}, {"id": 3}]`)
result, err := jq.Apply(data, `.[].id`)
// result: []any{1, 2, 3}

// Filter results
data := []byte(`[1, 2, 3, 4, 5]`)
result, err := jq.Apply(data, `.[] | select(. > 3)`)
// result: []any{4, 5}

// No results
data := []byte(`[1, 2, 3]`)
result, err := jq.Apply(data, `.[] | select(. > 10)`)
// result: nil
```

## Integration

### CLI Usage

```bash
# Extract specific field from response
gurl https://api.example.com/user --extract '.user.name'

# Extract array of IDs
gurl https://api.example.com/items --extract '.items[].id'
```

### MCP Usage

```json
{
  "method": "GET",
  "url": "https://api.example.com/data",
  "extract": ".results[].title"
}
```

Or with `http.continue`:

```json
{
  "response_id": "resp_abc123",
  "action": "extract",
  "extract": ".data | select(.status == \"active\")"
}
```

## Implementation Details

- Uses [gojq](https://github.com/itchyny/gojq) library for jq compatibility
- Deterministic output: same input always produces same result
- No side effects or external dependencies
- Thread-safe

## Testing

Run tests:
```bash
go test ./internal/jq
go test -v ./internal/jq          # verbose
go test -cover ./internal/jq      # with coverage
go test -race ./internal/jq       # race detection
```

Current test coverage: **95%**

## Supported jq Features

All standard jq operations are supported through gojq:
- Field access: `.field`, `.nested.field`
- Array operations: `.[]`, `.[0]`, `.[-1]`
- Filters: `select()`, `map()`, `filter()`
- Functions: `length`, `keys`, `values`, `has()`
- Operators: `|`, `+`, `-`, `*`, `/`, `and`, `or`
- Conditionals: `if-then-else`
- And more...

See [jq manual](https://jqlang.github.io/jq/manual/) for full syntax.

## Design Philosophy

Following gurl's core principles:

1. **Deterministic**: Same input → same output
2. **Explicit**: Clear error messages for invalid inputs
3. **Safe**: No hangs, no panics, proper error handling
4. **Simple**: One function, predictable behavior
