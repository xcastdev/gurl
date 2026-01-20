package output

import (
	"encoding/json"
	"fmt"

	"github.com/opencode-mit/gurl/internal/http"
)

// RawFormatter outputs only the response body with no JSON wrapper
// This is useful for piping to other tools or when you only want the body
type RawFormatter struct{}

// Format extracts and returns only the response body
func (f *RawFormatter) Format(response *http.Response) ([]byte, error) {
	if response == nil {
		return nil, fmt.Errorf("response is nil")
	}

	// If there was an error, return it as plain text
	if response.HasError() {
		return []byte(fmt.Sprintf("Error: %s - %s\n", response.Error.Code, response.Error.Message)), nil
	}

	body := response.Response.Body
	if body == nil {
		return []byte{}, nil
	}

	// Handle different body types
	switch v := body.(type) {
	case string:
		return []byte(v), nil
	case []byte:
		return v, nil
	case map[string]any, []any:
		// For structured data, marshal to JSON
		output, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("marshaling body to JSON: %w", err)
		}
		return output, nil
	default:
		// Fallback: convert to string
		return []byte(fmt.Sprintf("%v", v)), nil
	}
}
