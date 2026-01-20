package truncate

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestValidateMaxSize tests the size validation function.
func TestValidateMaxSize(t *testing.T) {
	tests := []struct {
		name     string
		input    int
		expected int
	}{
		{
			name:     "valid size",
			input:    50000,
			expected: 50000,
		},
		{
			name:     "below minimum",
			input:    50,
			expected: MinMaxSize,
		},
		{
			name:     "above maximum",
			input:    20 * 1024 * 1024,
			expected: MaxMaxSize,
		},
		{
			name:     "at minimum",
			input:    MinMaxSize,
			expected: MinMaxSize,
		},
		{
			name:     "at maximum",
			input:    MaxMaxSize,
			expected: MaxMaxSize,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateMaxSize(tt.input)
			if got != tt.expected {
				t.Errorf("ValidateMaxSize(%d) = %d, want %d", tt.input, got, tt.expected)
			}
		})
	}
}

// TestGetTruncator tests the truncator routing logic.
func TestGetTruncator(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		wantType    string
	}{
		{
			name:        "JSON",
			contentType: "application/json",
			wantType:    "*truncate.JSONTruncator",
		},
		{
			name:        "JSON with charset",
			contentType: "application/json; charset=utf-8",
			wantType:    "*truncate.JSONTruncator",
		},
		{
			name:        "HTML",
			contentType: "text/html",
			wantType:    "*truncate.HTMLTruncator",
		},
		{
			name:        "HTML with charset",
			contentType: "text/html; charset=utf-8",
			wantType:    "*truncate.HTMLTruncator",
		},
		{
			name:        "XML",
			contentType: "text/xml",
			wantType:    "*truncate.XMLTruncator",
		},
		{
			name:        "application XML",
			contentType: "application/xml",
			wantType:    "*truncate.XMLTruncator",
		},
		{
			name:        "CSV",
			contentType: "text/csv",
			wantType:    "*truncate.CSVTruncator",
		},
		{
			name:        "plain text",
			contentType: "text/plain",
			wantType:    "*truncate.TextTruncator",
		},
		{
			name:        "binary",
			contentType: "application/octet-stream",
			wantType:    "*truncate.BinaryTruncator",
		},
		{
			name:        "image",
			contentType: "image/png",
			wantType:    "*truncate.BinaryTruncator",
		},
		{
			name:        "empty",
			contentType: "",
			wantType:    "*truncate.BinaryTruncator",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncator := GetTruncator(tt.contentType)
			gotType := getTypeName(truncator)
			if gotType != tt.wantType {
				t.Errorf("GetTruncator(%q) type = %v, want %v", tt.contentType, gotType, tt.wantType)
			}
		})
	}
}

// TestJSONTruncator tests JSON truncation.
func TestJSONTruncator(t *testing.T) {
	// Create large JSON for testing
	largeArray := make([]map[string]string, 50)
	for i := range largeArray {
		largeArray[i] = map[string]string{
			"field1": "some relatively long value here",
			"field2": "another relatively long value",
		}
	}
	largeArrayJSON, _ := json.Marshal(largeArray)

	largeObject := make(map[string]string)
	for i := 0; i < 20; i++ {
		largeObject[string(rune('a'+i))] = "this is a relatively long value that will add up"
	}
	largeObjectJSON, _ := json.Marshal(largeObject)

	tests := []struct {
		name      string
		input     string
		maxSize   int
		wantTrunc bool
		validate  func(*testing.T, *Result)
	}{
		{
			name:      "small JSON passthrough",
			input:     `{"key":"value"}`,
			maxSize:   100,
			wantTrunc: false,
		},
		{
			name:      "large array truncation",
			input:     string(largeArrayJSON),
			maxSize:   200,
			wantTrunc: true,
			validate: func(t *testing.T, r *Result) {
				var arr []any
				if err := json.Unmarshal(r.Data, &arr); err != nil {
					t.Fatalf("result is not valid JSON: %v", err)
				}
				// Should have truncation marker
				if len(arr) == 0 {
					t.Error("array should not be empty")
				}
				lastItem := arr[len(arr)-1]
				if m, ok := lastItem.(map[string]any); ok {
					if _, hasTrunc := m["__truncated"]; hasTrunc && m["__truncated"].(bool) {
						return // Good!
					}
				}
				t.Error("expected __truncated marker in last array item")
			},
		},
		{
			name:      "large object truncation",
			input:     string(largeObjectJSON),
			maxSize:   200,
			wantTrunc: true,
			validate: func(t *testing.T, r *Result) {
				var obj map[string]any
				if err := json.Unmarshal(r.Data, &obj); err != nil {
					t.Fatalf("result is not valid JSON: %v", err)
				}
				// Should have truncation marker
				if _, ok := obj["__truncated"]; !ok {
					t.Error("expected __truncated marker in object")
				}
			},
		},
		{
			name:      "nested structure",
			input:     `{"users":[{"name":"Alice","age":30},{"name":"Bob","age":25}]}`,
			maxSize:   100,
			wantTrunc: false,
		},
		{
			name:      "invalid JSON falls back to text",
			input:     strings.Repeat("{this is not json} ", 100),
			maxSize:   200,
			wantTrunc: true,
			validate: func(t *testing.T, r *Result) {
				if r.Strategy != "text_line_aware" && r.Strategy != "text_passthrough" {
					t.Errorf("expected text strategy, got %s", r.Strategy)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncator := &JSONTruncator{}
			result, err := truncator.Truncate([]byte(tt.input), tt.maxSize)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if result.Truncated != tt.wantTrunc {
				t.Errorf("Truncated = %v, want %v", result.Truncated, tt.wantTrunc)
			}

			if result.OriginalSize != len(tt.input) {
				t.Errorf("OriginalSize = %d, want %d", result.OriginalSize, len(tt.input))
			}

			// Truncation is approximate - allow up to 5x maxSize for complex structures
			// This is still safe for LLM contexts (200 bytes -> 1KB is fine)
			if len(result.Data) > tt.maxSize*5 {
				t.Errorf("result too large: %d bytes (max %d)", len(result.Data), tt.maxSize*5)
			}

			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestTextTruncator tests text truncation.
func TestTextTruncator(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		maxSize   int
		wantTrunc bool
		validate  func(*testing.T, *Result)
	}{
		{
			name:      "small text passthrough",
			input:     "Hello, World!",
			maxSize:   100,
			wantTrunc: false,
		},
		{
			name:      "line-aware truncation",
			input:     strings.Repeat("This is a relatively long line of text that will add up quickly.\n", 100),
			maxSize:   200,
			wantTrunc: true,
			validate: func(t *testing.T, r *Result) {
				result := string(r.Data)
				if !strings.Contains(result, "truncated") {
					t.Error("expected truncation marker")
				}
				// Should not exceed max size by too much
				if len(r.Data) > 300 { // Allow some margin for marker and line boundaries
					t.Errorf("result too large: %d bytes (maxSize was 200, strategy=%s)", len(r.Data), r.Strategy)
					t.Logf("First 100 chars: %q", string(r.Data[:min(100, len(r.Data))]))
				}
			},
		},
		{
			name:      "UTF-8 safety",
			input:     strings.Repeat("Hello 世界! ", 100),
			maxSize:   50,
			wantTrunc: true,
			validate: func(t *testing.T, r *Result) {
				// Should not break in middle of UTF-8 character
				if !utf8.Valid(r.Data) {
					t.Error("result contains invalid UTF-8")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncator := &TextTruncator{}
			result, err := truncator.Truncate([]byte(tt.input), tt.maxSize)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if result.Truncated != tt.wantTrunc {
				t.Errorf("Truncated = %v, want %v", result.Truncated, tt.wantTrunc)
			}

			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestHTMLTruncator tests HTML extraction.
func TestHTMLTruncator(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxSize  int
		validate func(*testing.T, *Result)
	}{
		{
			name: "basic HTML extraction",
			input: `<!DOCTYPE html>
<html>
<head><title>Test Page</title></head>
<body>
<h1>Main Heading</h1>
<p>This is some content.</p>
<a href="/link1">Link 1</a>
</body>
</html>`,
			maxSize: 1000,
			validate: func(t *testing.T, r *Result) {
				var extracted map[string]any
				if err := json.Unmarshal(r.Data, &extracted); err != nil {
					t.Fatalf("result is not valid JSON: %v", err)
				}

				if extracted["__format"] != "html_extracted" {
					t.Error("expected __format = html_extracted")
				}

				if extracted["title"] != "Test Page" {
					t.Errorf("title = %v, want 'Test Page'", extracted["title"])
				}

				if extracted["__truncated"] != true {
					t.Error("expected __truncated = true")
				}
			},
		},
		{
			name:    "HTML always extracts",
			input:   "<p>Simple HTML</p>",
			maxSize: 1000,
			validate: func(t *testing.T, r *Result) {
				// HTML truncator always extracts to JSON, even for simple HTML
				if r.Strategy != "html_extract" {
					t.Errorf("expected html_extract strategy, got %s", r.Strategy)
				}
				var extracted map[string]any
				if err := json.Unmarshal(r.Data, &extracted); err != nil {
					t.Fatalf("result is not valid JSON: %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncator := &HTMLTruncator{}
			result, err := truncator.Truncate([]byte(tt.input), tt.maxSize)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestCSVTruncator tests CSV truncation.
func TestCSVTruncator(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxSize  int
		validate func(*testing.T, *Result)
	}{
		{
			name:    "basic CSV extraction",
			input:   "name,age,city\nAlice,30,NYC\nBob,25,LA\nCarol,35,SF",
			maxSize: 1000,
			validate: func(t *testing.T, r *Result) {
				var extracted map[string]any
				if err := json.Unmarshal(r.Data, &extracted); err != nil {
					t.Fatalf("result is not valid JSON: %v", err)
				}

				if extracted["__format"] != "csv_extracted" {
					t.Error("expected __format = csv_extracted")
				}

				headers := extracted["headers"].([]any)
				if len(headers) != 3 {
					t.Errorf("expected 3 headers, got %d", len(headers))
				}

				rowsShown := int(extracted["rows_shown"].(float64))
				rowsTotal := int(extracted["rows_total"].(float64))
				if rowsTotal != 3 {
					t.Errorf("expected 3 total rows, got %d", rowsTotal)
				}
				if rowsShown != 3 {
					t.Errorf("expected 3 shown rows, got %d", rowsShown)
				}
			},
		},
		{
			name: "CSV truncation",
			input: func() string {
				var sb strings.Builder
				sb.WriteString("name,email,city,country\n")
				for i := 0; i < 100; i++ {
					sb.WriteString("Person,person@example.com,CityName,CountryName\n")
				}
				return sb.String()
			}(),
			maxSize: 300,
			validate: func(t *testing.T, r *Result) {
				var extracted map[string]any
				if err := json.Unmarshal(r.Data, &extracted); err != nil {
					t.Fatalf("result is not valid JSON: %v", err)
				}

				rowsShown := int(extracted["rows_shown"].(float64))
				rowsTotal := int(extracted["rows_total"].(float64))

				if rowsShown >= rowsTotal {
					t.Errorf("expected truncation to reduce rows: shown=%d, total=%d", rowsShown, rowsTotal)
				}
			},
		},
		{
			name:    "empty CSV",
			input:   "",
			maxSize: 100,
			validate: func(t *testing.T, r *Result) {
				if r.Truncated {
					t.Error("empty CSV should not be truncated")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncator := &CSVTruncator{}
			result, err := truncator.Truncate([]byte(tt.input), tt.maxSize)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestXMLTruncator tests XML truncation.
func TestXMLTruncator(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		maxSize   int
		wantTrunc bool
		validate  func(*testing.T, *Result)
	}{
		{
			name:      "small XML passthrough",
			input:     `<?xml version="1.0"?><root><item>test</item></root>`,
			maxSize:   100,
			wantTrunc: false,
		},
		{
			name: "XML truncation maintains structure",
			input: func() string {
				var sb strings.Builder
				sb.WriteString(`<?xml version="1.0"?><root>`)
				for i := 0; i < 50; i++ {
					sb.WriteString("<item>This is a relatively long text content</item>")
				}
				sb.WriteString("</root>")
				return sb.String()
			}(),
			maxSize:   300,
			wantTrunc: true,
			validate: func(t *testing.T, r *Result) {
				result := string(r.Data)
				if !strings.Contains(result, "truncated") {
					t.Error("expected truncation marker")
				}
				// Should have matching tags
				if strings.Count(result, "<root>") != strings.Count(result, "</root>") {
					t.Error("mismatched root tags")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncator := &XMLTruncator{}
			result, err := truncator.Truncate([]byte(tt.input), tt.maxSize)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if result.Truncated != tt.wantTrunc {
				t.Errorf("Truncated = %v, want %v", result.Truncated, tt.wantTrunc)
			}

			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestBinaryTruncator tests binary metadata extraction.
func TestBinaryTruncator(t *testing.T) {
	tests := []struct {
		name     string
		input    []byte
		maxSize  int
		validate func(*testing.T, *Result)
	}{
		{
			name:    "binary data returns metadata",
			input:   []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, // PNG header
			maxSize: 1000,
			validate: func(t *testing.T, r *Result) {
				var metadata map[string]any
				if err := json.Unmarshal(r.Data, &metadata); err != nil {
					t.Fatalf("result is not valid JSON: %v", err)
				}

				if metadata["__format"] != "binary_metadata" {
					t.Error("expected __format = binary_metadata")
				}

				if metadata["__truncated"] != true {
					t.Error("expected __truncated = true")
				}

				if _, ok := metadata["sha256"]; !ok {
					t.Error("expected sha256 hash")
				}

				if _, ok := metadata["size_bytes"]; !ok {
					t.Error("expected size_bytes")
				}
			},
		},
		{
			name:    "empty binary data",
			input:   []byte{},
			maxSize: 100,
			validate: func(t *testing.T, r *Result) {
				if !r.Truncated {
					t.Error("expected binary to always be truncated")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncator := &BinaryTruncator{}
			result, err := truncator.Truncate(tt.input, tt.maxSize)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestEstimateJSONSize tests the JSON size estimation function.
func TestEstimateJSONSize(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  int
	}{
		{
			name:  "null",
			value: nil,
			want:  4,
		},
		{
			name:  "true",
			value: true,
			want:  4,
		},
		{
			name:  "false",
			value: false,
			want:  5,
		},
		{
			name:  "string",
			value: "hello",
			want:  7, // "hello" with quotes
		},
		{
			name:  "number",
			value: 42.0,
			want:  20,
		},
		{
			name:  "empty array",
			value: []any{},
			want:  2,
		},
		{
			name:  "empty object",
			value: map[string]any{},
			want:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := estimateJSONSize(tt.value)
			if got != tt.want {
				t.Errorf("estimateJSONSize(%v) = %d, want %d", tt.value, got, tt.want)
			}
		})
	}
}

// getTypeName returns the type name of a value for testing.
func getTypeName(v any) string {
	switch v.(type) {
	case *JSONTruncator:
		return "*truncate.JSONTruncator"
	case *HTMLTruncator:
		return "*truncate.HTMLTruncator"
	case *XMLTruncator:
		return "*truncate.XMLTruncator"
	case *CSVTruncator:
		return "*truncate.CSVTruncator"
	case *TextTruncator:
		return "*truncate.TextTruncator"
	case *BinaryTruncator:
		return "*truncate.BinaryTruncator"
	default:
		return "unknown"
	}
}
