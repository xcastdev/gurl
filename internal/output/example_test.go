package output_test

import (
	"os"

	"github.com/opencode-mit/gurl/internal/http"
	"github.com/opencode-mit/gurl/internal/output"
)

// ExampleWrite_json demonstrates JSON output formatting
func ExampleWrite_json() {
	response := &http.Response{
		Request: http.RequestMeta{
			Method: "GET",
			URL:    "https://api.example.com/users",
		},
		Response: http.ResponseMeta{
			Status:     200,
			StatusText: "OK",
			Headers: map[string]string{
				"content-type": "application/json",
			},
			Body: map[string]any{
				"users": []any{
					map[string]any{"id": 1, "name": "Alice"},
					map[string]any{"id": 2, "name": "Bob"},
				},
			},
		},
		TimingMS: 150,
		Size: http.SizeMeta{
			BodyBytes:     100,
			OriginalBytes: 100,
			Truncated:     false,
		},
	}

	config := output.Config{
		Type: output.TypeJSON,
	}

	_ = output.Write(response, config, os.Stdout)
}

// ExampleWrite_raw demonstrates raw body output
func ExampleWrite_raw() {
	response := &http.Response{
		Request: http.RequestMeta{
			Method: "GET",
			URL:    "https://example.com",
		},
		Response: http.ResponseMeta{
			Status:     200,
			StatusText: "OK",
			Headers:    map[string]string{},
			Body:       "Hello, World!",
		},
		TimingMS: 50,
		Size: http.SizeMeta{
			BodyBytes:     13,
			OriginalBytes: 13,
			Truncated:     false,
		},
	}

	config := output.Config{
		Type: output.TypeRaw,
	}

	_ = output.Write(response, config, os.Stdout)
	// Output: Hello, World!
}

// ExampleNewFormatter demonstrates creating different formatters
func ExampleNewFormatter() {
	// Create a JSON formatter
	jsonFormatter, _ := output.NewFormatter(output.TypeJSON)
	_ = jsonFormatter

	// Create a raw formatter
	rawFormatter, _ := output.NewFormatter(output.TypeRaw)
	_ = rawFormatter

	// Create a quiet formatter
	quietFormatter, _ := output.NewFormatter(output.TypeQuiet)
	_ = quietFormatter
}

// ExampleParseType demonstrates parsing output type from string
func ExampleParseType() {
	// Parse from command-line flag or config
	outputType, err := output.ParseType("json-pretty")
	if err != nil {
		panic(err)
	}

	config := output.Config{
		Type: outputType,
	}

	_ = config
}
