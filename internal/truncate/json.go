package truncate

import (
	"encoding/json"
	"fmt"
)

// JSONTruncator implements smart truncation for JSON content.
// It preserves structure, limits arrays, and marks truncation points with metadata.
type JSONTruncator struct{}

// Truncate performs structure-aware JSON truncation.
// It attempts to parse the JSON and intelligently truncate arrays and objects
// while preserving structure. Falls back to text truncation for invalid JSON.
func (t *JSONTruncator) Truncate(data []byte, maxSize int) (*Result, error) {
	maxSize = ValidateMaxSize(maxSize)

	if len(data) <= maxSize {
		return &Result{
			Data:         data,
			Truncated:    false,
			OriginalSize: len(data),
			Strategy:     "json_passthrough",
		}, nil
	}

	// Try to parse as JSON
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		// Fall back to text truncation for invalid JSON
		return (&TextTruncator{}).Truncate(data, maxSize)
	}

	// Recursively truncate the value
	truncated := t.truncateValue(parsed, maxSize)

	// Marshal back to JSON
	result, err := json.Marshal(truncated)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal truncated JSON: %w", err)
	}

	// If we're still too large, do a more aggressive truncation
	if len(result) > maxSize {
		result = t.aggressiveTruncate(truncated, maxSize)
	}

	return &Result{
		Data:         result,
		Truncated:    true,
		OriginalSize: len(data),
		Strategy:     "json_smart",
	}, nil
}

// truncateValue recursively truncates JSON values while preserving structure.
func (t *JSONTruncator) truncateValue(v any, budget int) any {
	switch val := v.(type) {
	case []any:
		return t.truncateArray(val, budget)
	case map[string]any:
		return t.truncateObject(val, budget)
	case string:
		return t.truncateString(val)
	default:
		return val
	}
}

// truncateArray limits array size and adds truncation metadata.
func (t *JSONTruncator) truncateArray(arr []any, budget int) any {
	if len(arr) == 0 {
		return arr
	}

	kept := []any{}
	size := 2 // Account for []

	for i, item := range arr {
		itemSize := estimateJSONSize(item)

		// Reserve space for truncation marker
		if size+itemSize+100 > budget {
			// Add truncation marker
			kept = append(kept, map[string]any{
				"__truncated": true,
				"__remaining": len(arr) - i,
				"__total":     len(arr),
			})
			break
		}

		kept = append(kept, t.truncateValue(item, itemSize))
		size += itemSize
	}

	return kept
}

// truncateObject truncates object fields intelligently.
func (t *JSONTruncator) truncateObject(obj map[string]any, budget int) any {
	if len(obj) == 0 {
		return obj
	}

	result := make(map[string]any)
	size := 2 // Account for {}
	count := 0
	total := len(obj)

	for key, value := range obj {
		itemSize := len(key) + estimateJSONSize(value) + 4 // key + value + overhead

		// Reserve space for truncation marker
		if size+itemSize+100 > budget {
			result["__truncated"] = true
			result["__remaining"] = total - count
			result["__total"] = total
			break
		}

		result[key] = t.truncateValue(value, itemSize)
		size += itemSize
		count++
	}

	return result
}

// truncateString limits individual string length.
func (t *JSONTruncator) truncateString(s string) string {
	const maxStringLen = 1000

	if len(s) <= maxStringLen {
		return s
	}

	return s[:maxStringLen] + "...[truncated]"
}

// aggressiveTruncate performs more aggressive truncation when smart truncation still exceeds budget.
func (t *JSONTruncator) aggressiveTruncate(v any, maxSize int) []byte {
	// Try progressively smaller budgets
	for budget := maxSize; budget > maxSize/4; budget = budget * 9 / 10 {
		truncated := t.truncateValue(v, budget)
		result, err := json.Marshal(truncated)
		if err == nil && len(result) <= maxSize {
			return result
		}
	}

	// Last resort: return minimal structure
	minimal := map[string]any{
		"__truncated": true,
		"__message":   "Response too large, use http.continue for more data",
		"__type":      fmt.Sprintf("%T", v),
	}

	result, _ := json.Marshal(minimal)
	return result
}

// estimateJSONSize estimates the JSON-encoded size of a value.
func estimateJSONSize(v any) int {
	switch val := v.(type) {
	case nil:
		return 4 // "null"
	case bool:
		if val {
			return 4 // "true"
		}
		return 5 // "false"
	case float64:
		return 20 // Conservative estimate for numbers
	case string:
		return len(val) + 2 // Add quotes
	case []any:
		size := 2 // []
		for _, item := range val {
			size += estimateJSONSize(item) + 1 // +1 for comma
		}
		return size
	case map[string]any:
		size := 2 // {}
		for key, value := range val {
			size += len(key) + 3 + estimateJSONSize(value) + 1 // key + "": + value + comma
		}
		return size
	default:
		// For unknown types, marshal and measure
		data, err := json.Marshal(v)
		if err != nil {
			return 0
		}
		return len(data)
	}
}
