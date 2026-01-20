// Package jq provides JSON query functionality using jq expressions.
//
// This package wraps github.com/itchyny/gojq to provide a simple API
// for applying jq expressions to JSON data with deterministic output.
//
// # Usage
//
// The primary function is Apply, which takes JSON bytes and a jq expression:
//
//	data := []byte(`{"name": "gurl", "version": "1.0"}`)
//	result, err := jq.Apply(data, `.name`)
//	// result: "gurl"
//
// # Return Values
//
// Apply returns different types based on the number of results:
//   - Zero results: nil
//   - Single result: the result value directly
//   - Multiple results: []any containing all results
//
// This ensures predictable output for both human and agent consumption.
//
// # Examples
//
// Extract a single field:
//
//	data := []byte(`{"status": "ok", "code": 200}`)
//	result, _ := jq.Apply(data, `.status`)
//	// result: "ok"
//
// Extract multiple values:
//
//	data := []byte(`[{"name": "alice"}, {"name": "bob"}]`)
//	result, _ := jq.Apply(data, `.[].name`)
//	// result: []any{"alice", "bob"}
//
// Filter with no results:
//
//	data := []byte(`[1, 2, 3]`)
//	result, _ := jq.Apply(data, `.[] | select(. > 10)`)
//	// result: nil
//
// # Error Handling
//
// Errors are returned for:
//   - Invalid JSON input
//   - Invalid jq expression syntax
//   - jq execution errors
//
// All errors are wrapped with context for debugging.
package jq

import (
	"encoding/json"
	"fmt"

	"github.com/itchyny/gojq"
)

// Apply applies a jq expression to JSON data and returns the result.
//
// The function handles different result counts:
//   - No results: returns nil
//   - Single result: returns the result directly
//   - Multiple results: returns a slice of results
//
// This ensures predictable, deterministic output for agent consumption.
func Apply(data []byte, expression string) (any, error) {
	// Parse JSON input
	var input any
	if err := json.Unmarshal(data, &input); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	// Parse jq expression
	query, err := gojq.Parse(expression)
	if err != nil {
		return nil, fmt.Errorf("invalid jq expression: %w", err)
	}

	// Execute query and collect results
	var results []any
	iter := query.Run(input)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		// Check for execution errors
		if err, ok := v.(error); ok {
			return nil, fmt.Errorf("jq execution error: %w", err)
		}
		results = append(results, v)
	}

	// Return appropriate format based on result count
	if len(results) == 0 {
		return nil, nil
	}
	if len(results) == 1 {
		return results[0], nil
	}
	return results, nil
}
