package output

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencode-mit/gurl/internal/http"
)

// TestNewFormatter tests formatter factory
func TestNewFormatter(t *testing.T) {
	tests := []struct {
		name       string
		outputType Type
		wantType   string
		wantErr    bool
	}{
		{
			name:       "json formatter",
			outputType: TypeJSON,
			wantType:   "*output.JSONFormatter",
			wantErr:    false,
		},
		{
			name:       "json-pretty formatter",
			outputType: TypeJSONPretty,
			wantType:   "*output.JSONFormatter",
			wantErr:    false,
		},
		{
			name:       "raw formatter",
			outputType: TypeRaw,
			wantType:   "*output.RawFormatter",
			wantErr:    false,
		},
		{
			name:       "quiet formatter",
			outputType: TypeQuiet,
			wantType:   "*output.QuietFormatter",
			wantErr:    false,
		},
		{
			name:       "unknown formatter",
			outputType: "unknown",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewFormatter(tt.outputType)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewFormatter() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if got == nil {
					t.Errorf("NewFormatter() returned nil formatter")
				}
			}
		})
	}
}

// TestJSONFormatter tests JSON output formatting
func TestJSONFormatter(t *testing.T) {
	tests := []struct {
		name     string
		response *http.Response
		pretty   bool
		wantErr  bool
		validate func(t *testing.T, output []byte)
	}{
		{
			name: "simple successful response",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://api.example.com/test",
				},
				Response: http.ResponseMeta{
					Status:     200,
					StatusText: "OK",
					Headers: map[string]string{
						"content-type": "application/json",
					},
					Body: map[string]any{
						"message": "success",
						"data":    []any{1, 2, 3},
					},
				},
				TimingMS: 123,
				Size: http.SizeMeta{
					BodyBytes:     50,
					OriginalBytes: 50,
					Truncated:     false,
				},
			},
			pretty:  false,
			wantErr: false,
			validate: func(t *testing.T, output []byte) {
				var result map[string]any
				if err := json.Unmarshal(output, &result); err != nil {
					t.Fatalf("failed to unmarshal JSON: %v", err)
				}
				if result["timing_ms"] != float64(123) {
					t.Errorf("timing_ms = %v, want 123", result["timing_ms"])
				}
				// Verify it's compact (no newlines except at end)
				if bytes.Count(output, []byte("\n")) > 0 {
					t.Errorf("compact JSON should not contain newlines")
				}
			},
		},
		{
			name: "pretty formatted response",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "POST",
					URL:    "https://api.example.com/create",
				},
				Response: http.ResponseMeta{
					Status:     201,
					StatusText: "Created",
					Headers: map[string]string{
						"content-type": "application/json",
					},
					Body: map[string]any{
						"id":   "12345",
						"name": "test",
					},
				},
				TimingMS: 456,
				Size: http.SizeMeta{
					BodyBytes:     100,
					OriginalBytes: 100,
					Truncated:     false,
				},
			},
			pretty:  true,
			wantErr: false,
			validate: func(t *testing.T, output []byte) {
				// Verify it's pretty formatted (has newlines and indentation)
				if !bytes.Contains(output, []byte("\n")) {
					t.Errorf("pretty JSON should contain newlines")
				}
				if !bytes.Contains(output, []byte("  ")) {
					t.Errorf("pretty JSON should contain 2-space indentation")
				}
				// Verify valid JSON
				var result map[string]any
				if err := json.Unmarshal(output, &result); err != nil {
					t.Fatalf("failed to unmarshal JSON: %v", err)
				}
			},
		},
		{
			name: "response with error",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://api.example.com/error",
				},
				Response: http.ResponseMeta{
					Status:     500,
					StatusText: "Internal Server Error",
					Headers:    map[string]string{},
					Body:       nil,
				},
				TimingMS: 100,
				Error: &http.ErrorMeta{
					Code:    "server_error",
					Message: "Internal server error occurred",
				},
				Size: http.SizeMeta{
					BodyBytes:     0,
					OriginalBytes: 0,
					Truncated:     false,
				},
			},
			pretty:  false,
			wantErr: false,
			validate: func(t *testing.T, output []byte) {
				var result map[string]any
				if err := json.Unmarshal(output, &result); err != nil {
					t.Fatalf("failed to unmarshal JSON: %v", err)
				}
				errorData, ok := result["error"].(map[string]any)
				if !ok {
					t.Fatalf("error field missing or wrong type")
				}
				if errorData["code"] != "server_error" {
					t.Errorf("error.code = %v, want server_error", errorData["code"])
				}
			},
		},
		{
			name: "truncated response",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://api.example.com/large",
				},
				Response: http.ResponseMeta{
					Status:     200,
					StatusText: "OK",
					Headers: map[string]string{
						"content-type": "application/json",
					},
					Body: map[string]any{
						"data": []any{1, 2, 3},
					},
				},
				TimingMS: 200,
				Size: http.SizeMeta{
					BodyBytes:     1000,
					OriginalBytes: 100000,
					Truncated:     true,
					Strategy:      "json_smart",
					ResponseID:    "resp_12345",
				},
			},
			pretty:  false,
			wantErr: false,
			validate: func(t *testing.T, output []byte) {
				var result map[string]any
				if err := json.Unmarshal(output, &result); err != nil {
					t.Fatalf("failed to unmarshal JSON: %v", err)
				}
				sizeData, ok := result["size"].(map[string]any)
				if !ok {
					t.Fatalf("size field missing or wrong type")
				}
				if sizeData["truncated"] != true {
					t.Errorf("size.truncated = %v, want true", sizeData["truncated"])
				}
				if sizeData["response_id"] != "resp_12345" {
					t.Errorf("size.response_id = %v, want resp_12345", sizeData["response_id"])
				}
			},
		},
		{
			name:     "nil response",
			response: nil,
			pretty:   false,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := &JSONFormatter{Pretty: tt.pretty}
			output, err := formatter.Format(tt.response)
			if (err != nil) != tt.wantErr {
				t.Errorf("Format() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && tt.validate != nil {
				tt.validate(t, output)
			}
		})
	}
}

// TestRawFormatter tests raw body output formatting
func TestRawFormatter(t *testing.T) {
	tests := []struct {
		name     string
		response *http.Response
		want     string
		wantErr  bool
	}{
		{
			name: "string body",
			response: &http.Response{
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
				TimingMS: 100,
				Size: http.SizeMeta{
					BodyBytes:     13,
					OriginalBytes: 13,
					Truncated:     false,
				},
			},
			want:    "Hello, World!",
			wantErr: false,
		},
		{
			name: "json object body",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://api.example.com",
				},
				Response: http.ResponseMeta{
					Status:     200,
					StatusText: "OK",
					Headers:    map[string]string{},
					Body: map[string]any{
						"name": "test",
						"id":   123,
					},
				},
				TimingMS: 100,
				Size: http.SizeMeta{
					BodyBytes:     20,
					OriginalBytes: 20,
					Truncated:     false,
				},
			},
			want:    `{"id":123,"name":"test"}`,
			wantErr: false,
		},
		{
			name: "json array body",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://api.example.com",
				},
				Response: http.ResponseMeta{
					Status:     200,
					StatusText: "OK",
					Headers:    map[string]string{},
					Body:       []any{1, 2, 3},
				},
				TimingMS: 100,
				Size: http.SizeMeta{
					BodyBytes:     7,
					OriginalBytes: 7,
					Truncated:     false,
				},
			},
			want:    `[1,2,3]`,
			wantErr: false,
		},
		{
			name: "bytes body",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://example.com",
				},
				Response: http.ResponseMeta{
					Status:     200,
					StatusText: "OK",
					Headers:    map[string]string{},
					Body:       []byte("binary data"),
				},
				TimingMS: 100,
				Size: http.SizeMeta{
					BodyBytes:     11,
					OriginalBytes: 11,
					Truncated:     false,
				},
			},
			want:    "binary data",
			wantErr: false,
		},
		{
			name: "empty body",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "HEAD",
					URL:    "https://example.com",
				},
				Response: http.ResponseMeta{
					Status:     200,
					StatusText: "OK",
					Headers:    map[string]string{},
					Body:       nil,
				},
				TimingMS: 50,
				Size: http.SizeMeta{
					BodyBytes:     0,
					OriginalBytes: 0,
					Truncated:     false,
				},
			},
			want:    "",
			wantErr: false,
		},
		{
			name: "error response",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://example.com",
				},
				Response: http.ResponseMeta{
					Status:     500,
					StatusText: "Internal Server Error",
					Headers:    map[string]string{},
					Body:       nil,
				},
				TimingMS: 100,
				Error: &http.ErrorMeta{
					Code:    "network_error",
					Message: "Connection failed",
				},
				Size: http.SizeMeta{
					BodyBytes:     0,
					OriginalBytes: 0,
					Truncated:     false,
				},
			},
			want:    "Error: network_error - Connection failed\n",
			wantErr: false,
		},
		{
			name:     "nil response",
			response: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := &RawFormatter{}
			output, err := formatter.Format(tt.response)
			if (err != nil) != tt.wantErr {
				t.Errorf("Format() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				got := string(output)
				if got != tt.want {
					t.Errorf("Format() = %q, want %q", got, tt.want)
				}
			}
		})
	}
}

// TestQuietFormatter tests quiet mode output
func TestQuietFormatter(t *testing.T) {
	tests := []struct {
		name     string
		response *http.Response
		want     string
		wantErr  bool
	}{
		{
			name: "successful response - no output",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://example.com",
				},
				Response: http.ResponseMeta{
					Status:     200,
					StatusText: "OK",
					Headers:    map[string]string{},
					Body:       "success",
				},
				TimingMS: 100,
				Size: http.SizeMeta{
					BodyBytes:     7,
					OriginalBytes: 7,
					Truncated:     false,
				},
			},
			want:    "",
			wantErr: false,
		},
		{
			name: "error response - show error",
			response: &http.Response{
				Request: http.RequestMeta{
					Method: "GET",
					URL:    "https://example.com",
				},
				Response: http.ResponseMeta{
					Status:     404,
					StatusText: "Not Found",
					Headers:    map[string]string{},
					Body:       nil,
				},
				TimingMS: 100,
				Error: &http.ErrorMeta{
					Code:    "not_found",
					Message: "Resource not found",
				},
				Size: http.SizeMeta{
					BodyBytes:     0,
					OriginalBytes: 0,
					Truncated:     false,
				},
			},
			want:    "Error: not_found - Resource not found",
			wantErr: false,
		},
		{
			name:     "nil response",
			response: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := &QuietFormatter{}
			output, err := formatter.Format(tt.response)
			if (err != nil) != tt.wantErr {
				t.Errorf("Format() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				got := string(output)
				if got != tt.want {
					t.Errorf("Format() = %q, want %q", got, tt.want)
				}
			}
		})
	}
}

// TestWrite tests the Write function with different configurations
func TestWrite(t *testing.T) {
	response := &http.Response{
		Request: http.RequestMeta{
			Method: "GET",
			URL:    "https://example.com",
		},
		Response: http.ResponseMeta{
			Status:     200,
			StatusText: "OK",
			Headers:    map[string]string{},
			Body:       "test response",
		},
		TimingMS: 100,
		Size: http.SizeMeta{
			BodyBytes:     13,
			OriginalBytes: 13,
			Truncated:     false,
		},
	}

	t.Run("write to stdout", func(t *testing.T) {
		var buf bytes.Buffer
		config := Config{
			Type: TypeRaw,
		}

		err := Write(response, config, &buf)
		if err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		got := buf.String()
		want := "test response\n"
		if got != want {
			t.Errorf("Write() = %q, want %q", got, want)
		}
	})

	t.Run("write to file", func(t *testing.T) {
		tmpDir := t.TempDir()
		outputPath := filepath.Join(tmpDir, "output.json")

		config := Config{
			Type:       TypeJSON,
			OutputPath: outputPath,
		}

		var buf bytes.Buffer
		err := Write(response, config, &buf)
		if err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		// Verify file was created
		if _, err := os.Stat(outputPath); os.IsNotExist(err) {
			t.Errorf("output file was not created")
		}

		// Verify file contents
		content, err := os.ReadFile(outputPath)
		if err != nil {
			t.Fatalf("failed to read output file: %v", err)
		}

		var result map[string]any
		if err := json.Unmarshal(content, &result); err != nil {
			t.Errorf("output file does not contain valid JSON: %v", err)
		}

		// Verify stdout buffer is empty (output went to file)
		if buf.Len() > 0 {
			t.Errorf("expected no stdout output when writing to file, got: %q", buf.String())
		}
	})

	t.Run("quiet mode produces no output", func(t *testing.T) {
		var buf bytes.Buffer
		config := Config{
			Type: TypeQuiet,
		}

		err := Write(response, config, &buf)
		if err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		// Should have no output for successful response
		if buf.Len() > 0 {
			t.Errorf("expected no output in quiet mode for success, got: %q", buf.String())
		}
	})

	t.Run("json output includes newline", func(t *testing.T) {
		var buf bytes.Buffer
		config := Config{
			Type: TypeJSON,
		}

		err := Write(response, config, &buf)
		if err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		output := buf.String()
		if !strings.HasSuffix(output, "\n") {
			t.Errorf("JSON output should end with newline")
		}
	})

	t.Run("raw output no extra newline", func(t *testing.T) {
		var buf bytes.Buffer
		config := Config{
			Type: TypeRaw,
		}

		err := Write(response, config, &buf)
		if err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		// Raw mode should still add newline for terminal output
		output := buf.String()
		if output != "test response\n" {
			t.Errorf("Raw output = %q, want %q", output, "test response\n")
		}
	})
}

// TestParseType tests type string parsing
func TestParseType(t *testing.T) {
	tests := []struct {
		input   string
		want    Type
		wantErr bool
	}{
		{input: "json", want: TypeJSON, wantErr: false},
		{input: "json-pretty", want: TypeJSONPretty, wantErr: false},
		{input: "pretty", want: TypeJSONPretty, wantErr: false},
		{input: "raw", want: TypeRaw, wantErr: false},
		{input: "quiet", want: TypeQuiet, wantErr: false},
		{input: "invalid", want: "", wantErr: true},
		{input: "", want: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseType(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseType(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseType(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// TestDefaultConfig tests default configuration
func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

	if config.Type != TypeJSON {
		t.Errorf("DefaultConfig().Type = %v, want %v", config.Type, TypeJSON)
	}

	if config.OutputPath != "" {
		t.Errorf("DefaultConfig().OutputPath = %v, want empty string", config.OutputPath)
	}
}

// TestDeterministicOutput tests that JSON output is deterministic
func TestDeterministicOutput(t *testing.T) {
	response := &http.Response{
		Request: http.RequestMeta{
			Method: "GET",
			URL:    "https://api.example.com/test",
			Headers: map[string]string{
				"accept": "application/json",
			},
		},
		Response: http.ResponseMeta{
			Status:     200,
			StatusText: "OK",
			Headers: map[string]string{
				"content-type": "application/json",
			},
			Body: map[string]any{
				"items": []any{
					map[string]any{"id": 1, "name": "first"},
					map[string]any{"id": 2, "name": "second"},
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

	formatter := &JSONFormatter{Pretty: false}

	// Format multiple times
	output1, err := formatter.Format(response)
	if err != nil {
		t.Fatalf("Format() error = %v", err)
	}

	output2, err := formatter.Format(response)
	if err != nil {
		t.Fatalf("Format() error = %v", err)
	}

	// Output should be identical
	if !bytes.Equal(output1, output2) {
		t.Errorf("JSON output is not deterministic:\n%s\n!=\n%s", output1, output2)
	}
}
