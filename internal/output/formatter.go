// Package output provides formatters for HTTP responses with multiple output modes.
//
// The package supports four output formats:
//   - JSON (default): Deterministic JSON schema with full request/response metadata
//   - JSON Pretty: Same as JSON but with 2-space indentation
//   - Raw: Body only, no JSON wrapper (for piping to other tools)
//   - Quiet: Suppress all output except errors
//
// Usage:
//
//	config := output.Config{
//	    Type: output.TypeJSON,
//	    OutputPath: "", // empty for stdout
//	}
//	err := output.Write(response, config, os.Stdout)
package output

import (
	"fmt"
	"io"
	"os"

	"github.com/opencode-mit/gurl/internal/http"
)

// Formatter defines the interface for formatting HTTP responses
type Formatter interface {
	// Format converts an HTTP response to the desired output format
	Format(response *http.Response) ([]byte, error)
}

// Type represents the output format type
type Type string

const (
	// TypeJSON is the default JSON output format (deterministic schema)
	TypeJSON Type = "json"
	// TypeJSONPretty is the pretty-printed JSON output format (2-space indentation)
	TypeJSONPretty Type = "json-pretty"
	// TypeRaw outputs only the response body with no wrapper
	TypeRaw Type = "raw"
	// TypeQuiet suppresses all output except errors
	TypeQuiet Type = "quiet"
)

// Config holds configuration for output formatting
type Config struct {
	// Type specifies the output format
	Type Type
	// OutputPath specifies a file path to write output to (empty for stdout)
	OutputPath string
}

// DefaultConfig returns the default output configuration
func DefaultConfig() Config {
	return Config{
		Type: TypeJSON,
	}
}

// NewFormatter creates a new formatter based on the output type
func NewFormatter(outputType Type) (Formatter, error) {
	switch outputType {
	case TypeJSON:
		return &JSONFormatter{Pretty: false}, nil
	case TypeJSONPretty:
		return &JSONFormatter{Pretty: true}, nil
	case TypeRaw:
		return &RawFormatter{}, nil
	case TypeQuiet:
		return &QuietFormatter{}, nil
	default:
		return nil, fmt.Errorf("unknown output type: %s", outputType)
	}
}

// Write formats the response and writes it to the appropriate destination
func Write(response *http.Response, config Config, writer io.Writer) error {
	formatter, err := NewFormatter(config.Type)
	if err != nil {
		return fmt.Errorf("creating formatter: %w", err)
	}

	output, err := formatter.Format(response)
	if err != nil {
		return fmt.Errorf("formatting response: %w", err)
	}

	// If no output (quiet mode), skip writing
	if len(output) == 0 {
		return nil
	}

	// Write to file if output path specified
	if config.OutputPath != "" {
		if err := os.WriteFile(config.OutputPath, output, 0644); err != nil {
			return fmt.Errorf("writing to file %s: %w", config.OutputPath, err)
		}
		return nil
	}

	// Write to provided writer (typically stdout)
	if _, err := writer.Write(output); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	// Add newline for better terminal output (unless empty)
	if len(output) > 0 {
		if _, err := writer.Write([]byte("\n")); err != nil {
			return fmt.Errorf("writing newline: %w", err)
		}
	}

	return nil
}

// ParseType converts a string to an output Type
func ParseType(s string) (Type, error) {
	switch s {
	case "json":
		return TypeJSON, nil
	case "json-pretty", "pretty":
		return TypeJSONPretty, nil
	case "raw":
		return TypeRaw, nil
	case "quiet":
		return TypeQuiet, nil
	default:
		return "", fmt.Errorf("invalid output type: %s (valid: json, json-pretty, raw, quiet)", s)
	}
}
