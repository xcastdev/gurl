package output

import (
	"encoding/json"
	"fmt"

	"github.com/opencode-mit/gurl/internal/http"
)

// JSONFormatter formats responses as JSON with deterministic schema
type JSONFormatter struct {
	// Pretty enables pretty-printing with 2-space indentation
	Pretty bool
}

// Format converts the HTTP response to JSON format
func (f *JSONFormatter) Format(response *http.Response) ([]byte, error) {
	if response == nil {
		return nil, fmt.Errorf("response is nil")
	}

	// Use deterministic JSON schema from http.Response
	var output []byte
	var err error

	if f.Pretty {
		output, err = json.MarshalIndent(response, "", "  ")
	} else {
		output, err = json.Marshal(response)
	}

	if err != nil {
		return nil, fmt.Errorf("marshaling response to JSON: %w", err)
	}

	return output, nil
}
