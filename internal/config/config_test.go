package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRequestDefinition(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		env     map[string]string
		want    *RequestDefinition
		wantErr bool
	}{
		{
			name: "minimal valid request",
			yaml: `url: https://api.example.com`,
			want: &RequestDefinition{
				Method:  "GET",
				URL:     "https://api.example.com",
				Headers: map[string]string{},
				Query:   map[string]string{},
			},
		},
		{
			name: "full request with all fields",
			yaml: `
method: POST
url: https://api.example.com/items
headers:
  Authorization: Bearer token123
  Content-Type: application/json
query:
  page: "1"
  limit: "10"
body:
  name: example
  tags:
    - test
    - demo
options:
  timeout: 10s
  retry: 3
  follow_redirects: true
  max_size: 100000
  extract: .data
  save_to: /tmp/response.json
`,
			want: &RequestDefinition{
				Method: "POST",
				URL:    "https://api.example.com/items",
				Headers: map[string]string{
					"Authorization": "Bearer token123",
					"Content-Type":  "application/json",
				},
				Query: map[string]string{
					"page":  "1",
					"limit": "10",
				},
				Body: map[string]any{
					"name": "example",
					"tags": []any{"test", "demo"},
				},
				Options: RequestOptions{
					Timeout:         "10s",
					Retry:           3,
					FollowRedirects: boolPtr(true),
					MaxSize:         100000,
					Extract:         ".data",
					SaveTo:          "/tmp/response.json",
				},
			},
		},
		{
			name: "environment variable expansion",
			yaml: `
method: GET
url: https://api.example.com/${ENDPOINT}
headers:
  Authorization: Bearer ${TOKEN}
  X-Custom: prefix-${VAR}-suffix
`,
			env: map[string]string{
				"ENDPOINT": "users",
				"TOKEN":    "secret123",
				"VAR":      "value",
			},
			want: &RequestDefinition{
				Method: "GET",
				URL:    "https://api.example.com/users",
				Headers: map[string]string{
					"Authorization": "Bearer secret123",
					"X-Custom":      "prefix-value-suffix",
				},
				Query: map[string]string{},
			},
		},
		{
			name: "missing environment variable expands to empty",
			yaml: `
url: https://api.example.com
headers:
  Authorization: Bearer ${MISSING_TOKEN}
`,
			want: &RequestDefinition{
				Method: "GET",
				URL:    "https://api.example.com",
				Headers: map[string]string{
					"Authorization": "Bearer",
				},
				Query: map[string]string{},
			},
		},
		{
			name: "method normalization",
			yaml: `
method: post
url: https://api.example.com
`,
			want: &RequestDefinition{
				Method:  "POST",
				URL:     "https://api.example.com",
				Headers: map[string]string{},
				Query:   map[string]string{},
			},
		},
		{
			name: "follow_redirects false",
			yaml: `
url: https://api.example.com
options:
  follow_redirects: false
`,
			want: &RequestDefinition{
				Method:  "GET",
				URL:     "https://api.example.com",
				Headers: map[string]string{},
				Query:   map[string]string{},
				Options: RequestOptions{
					FollowRedirects: boolPtr(false),
				},
			},
		},
		{
			name:    "missing url",
			yaml:    `method: GET`,
			wantErr: true,
		},
		{
			name: "invalid method",
			yaml: `
method: INVALID
url: https://api.example.com
`,
			wantErr: true,
		},
		{
			name: "invalid timeout format",
			yaml: `
url: https://api.example.com
options:
  timeout: invalid
`,
			wantErr: true,
		},
		{
			name: "negative retry",
			yaml: `
url: https://api.example.com
options:
  retry: -1
`,
			wantErr: true,
		},
		{
			name: "negative max_size",
			yaml: `
url: https://api.example.com
options:
  max_size: -100
`,
			wantErr: true,
		},
		{
			name:    "invalid yaml",
			yaml:    `invalid: yaml: content: [`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Set environment variables
			for k, v := range tt.env {
				os.Setenv(k, v)
				defer os.Unsetenv(k)
			}

			// Create temp file
			tmpDir := t.TempDir()
			tmpFile := filepath.Join(tmpDir, "request.yaml")
			if err := os.WriteFile(tmpFile, []byte(tt.yaml), 0600); err != nil {
				t.Fatalf("failed to create temp file: %v", err)
			}

			// Load definition
			got, err := LoadRequestDefinition(tmpFile)
			if (err != nil) != tt.wantErr {
				t.Errorf("LoadRequestDefinition() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}

			// Compare results
			if got.Method != tt.want.Method {
				t.Errorf("Method = %v, want %v", got.Method, tt.want.Method)
			}
			if got.URL != tt.want.URL {
				t.Errorf("URL = %v, want %v", got.URL, tt.want.URL)
			}
			if !mapEqual(got.Headers, tt.want.Headers) {
				t.Errorf("Headers = %v, want %v", got.Headers, tt.want.Headers)
			}
			if !mapEqual(got.Query, tt.want.Query) {
				t.Errorf("Query = %v, want %v", got.Query, tt.want.Query)
			}
			if got.Options.Timeout != tt.want.Options.Timeout {
				t.Errorf("Options.Timeout = %v, want %v", got.Options.Timeout, tt.want.Options.Timeout)
			}
			if got.Options.Retry != tt.want.Options.Retry {
				t.Errorf("Options.Retry = %v, want %v", got.Options.Retry, tt.want.Options.Retry)
			}
			if !boolPtrEqual(got.Options.FollowRedirects, tt.want.Options.FollowRedirects) {
				t.Errorf("Options.FollowRedirects = %v, want %v", ptrString(got.Options.FollowRedirects), ptrString(tt.want.Options.FollowRedirects))
			}
			if got.Options.MaxSize != tt.want.Options.MaxSize {
				t.Errorf("Options.MaxSize = %v, want %v", got.Options.MaxSize, tt.want.Options.MaxSize)
			}
			if got.Options.Extract != tt.want.Options.Extract {
				t.Errorf("Options.Extract = %v, want %v", got.Options.Extract, tt.want.Options.Extract)
			}
			if got.Options.SaveTo != tt.want.Options.SaveTo {
				t.Errorf("Options.SaveTo = %v, want %v", got.Options.SaveTo, tt.want.Options.SaveTo)
			}
		})
	}
}

func TestValidateDefinition(t *testing.T) {
	tests := []struct {
		name    string
		def     *RequestDefinition
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid minimal",
			def: &RequestDefinition{
				URL: "https://api.example.com",
			},
			wantErr: false,
		},
		{
			name: "valid with all fields",
			def: &RequestDefinition{
				Method: "POST",
				URL:    "https://api.example.com",
				Options: RequestOptions{
					Timeout: "10s",
					Retry:   3,
					MaxSize: 50000,
				},
			},
			wantErr: false,
		},
		{
			name:    "missing url",
			def:     &RequestDefinition{},
			wantErr: true,
			errMsg:  "url",
		},
		{
			name: "invalid method",
			def: &RequestDefinition{
				Method: "INVALID",
				URL:    "https://api.example.com",
			},
			wantErr: true,
			errMsg:  "method",
		},
		{
			name: "invalid timeout",
			def: &RequestDefinition{
				URL: "https://api.example.com",
				Options: RequestOptions{
					Timeout: "not-a-duration",
				},
			},
			wantErr: true,
			errMsg:  "timeout",
		},
		{
			name: "negative retry",
			def: &RequestDefinition{
				URL: "https://api.example.com",
				Options: RequestOptions{
					Retry: -5,
				},
			},
			wantErr: true,
			errMsg:  "retry",
		},
		{
			name: "negative max_size",
			def: &RequestDefinition{
				URL: "https://api.example.com",
				Options: RequestOptions{
					MaxSize: -1000,
				},
			},
			wantErr: true,
			errMsg:  "max_size",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDefinition(tt.def)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateDefinition() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr && err != nil {
				errStr := err.Error()
				if tt.errMsg != "" && !contains(errStr, tt.errMsg) {
					t.Errorf("validateDefinition() error = %v, want error containing %q", err, tt.errMsg)
				}
			}
		})
	}
}

func TestIsValidDuration(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"10s", true},
		{"500ms", true},
		{"1m", true},
		{"2h", true},
		{"100ns", true},
		{"50us", true},
		{"50µs", true},
		{"1m30s", true}, // Go accepts this
		{"", false},
		{"10", false},
		{"s", false},
		{"invalid", false},
		{"10x", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := isValidDuration(tt.input)
			if got != tt.want {
				t.Errorf("isValidDuration(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestApplyDefaults(t *testing.T) {
	tests := []struct {
		name string
		def  *RequestDefinition
		want *RequestDefinition
	}{
		{
			name: "sets default method",
			def: &RequestDefinition{
				URL: "https://api.example.com",
			},
			want: &RequestDefinition{
				Method:  "GET",
				URL:     "https://api.example.com",
				Headers: map[string]string{},
				Query:   map[string]string{},
			},
		},
		{
			name: "normalizes method to uppercase",
			def: &RequestDefinition{
				Method: "post",
				URL:    "https://api.example.com",
			},
			want: &RequestDefinition{
				Method:  "POST",
				URL:     "https://api.example.com",
				Headers: map[string]string{},
				Query:   map[string]string{},
			},
		},
		{
			name: "initializes nil maps",
			def: &RequestDefinition{
				Method:  "GET",
				URL:     "https://api.example.com",
				Headers: nil,
				Query:   nil,
			},
			want: &RequestDefinition{
				Method:  "GET",
				URL:     "https://api.example.com",
				Headers: map[string]string{},
				Query:   map[string]string{},
			},
		},
		{
			name: "preserves existing headers and query",
			def: &RequestDefinition{
				Method: "GET",
				URL:    "https://api.example.com",
				Headers: map[string]string{
					"Authorization": "Bearer token",
				},
				Query: map[string]string{
					"page": "1",
				},
			},
			want: &RequestDefinition{
				Method: "GET",
				URL:    "https://api.example.com",
				Headers: map[string]string{
					"Authorization": "Bearer token",
				},
				Query: map[string]string{
					"page": "1",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applyDefaults(tt.def)
			if tt.def.Method != tt.want.Method {
				t.Errorf("Method = %v, want %v", tt.def.Method, tt.want.Method)
			}
			if tt.def.Headers == nil {
				t.Error("Headers should not be nil after applyDefaults")
			}
			if tt.def.Query == nil {
				t.Error("Query should not be nil after applyDefaults")
			}
			if !mapEqual(tt.def.Headers, tt.want.Headers) {
				t.Errorf("Headers = %v, want %v", tt.def.Headers, tt.want.Headers)
			}
			if !mapEqual(tt.def.Query, tt.want.Query) {
				t.Errorf("Query = %v, want %v", tt.def.Query, tt.want.Query)
			}
		})
	}
}

// Helper functions

func boolPtr(b bool) *bool {
	return &b
}

func boolPtrEqual(a, b *bool) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func ptrString(b *bool) string {
	if b == nil {
		return "nil"
	}
	if *b {
		return "true"
	}
	return "false"
}

func mapEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
