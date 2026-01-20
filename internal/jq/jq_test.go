package jq

import (
	"reflect"
	"testing"
)

func TestApply(t *testing.T) {
	tests := []struct {
		name        string
		data        []byte
		expression  string
		want        any
		wantErr     bool
		errContains string
	}{
		// Zero results
		{
			name:       "zero results - empty array filter",
			data:       []byte(`[1, 2, 3]`),
			expression: `.[] | select(. > 10)`,
			want:       nil,
			wantErr:    false,
		},
		{
			name:       "zero results - empty object filter",
			data:       []byte(`{"name": "test", "value": 5}`),
			expression: `.missing`,
			want:       nil,
			wantErr:    false,
		},

		// Single result
		{
			name:       "single result - identity",
			data:       []byte(`{"name": "test"}`),
			expression: `.`,
			want:       map[string]any{"name": "test"},
			wantErr:    false,
		},
		{
			name:       "single result - field access",
			data:       []byte(`{"name": "gurl", "version": "1.0"}`),
			expression: `.name`,
			want:       "gurl",
			wantErr:    false,
		},
		{
			name:       "single result - nested field",
			data:       []byte(`{"user": {"id": 123, "name": "alice"}}`),
			expression: `.user.name`,
			want:       "alice",
			wantErr:    false,
		},
		{
			name:       "single result - array length",
			data:       []byte(`[1, 2, 3, 4, 5]`),
			expression: `length`,
			want:       5, // gojq returns int for length
			wantErr:    false,
		},
		{
			name:       "single result - object keys",
			data:       []byte(`{"a": 1, "b": 2, "c": 3}`),
			expression: `keys`,
			want:       []any{"a", "b", "c"},
			wantErr:    false,
		},
		{
			name:       "single result - map transformation",
			data:       []byte(`[1, 2, 3]`),
			expression: `map(. * 2)`,
			want:       []any{float64(2), float64(4), float64(6)},
			wantErr:    false,
		},
		{
			name:       "single result - boolean expression",
			data:       []byte(`{"count": 10}`),
			expression: `.count > 5`,
			want:       true,
			wantErr:    false,
		},
		{
			name:       "single result - string concatenation",
			data:       []byte(`{"first": "hello", "second": "world"}`),
			expression: `.first + " " + .second`,
			want:       "hello world",
			wantErr:    false,
		},

		// Multiple results
		{
			name:       "multiple results - array elements",
			data:       []byte(`[1, 2, 3]`),
			expression: `.[]`,
			want:       []any{float64(1), float64(2), float64(3)},
			wantErr:    false,
		},
		{
			name:       "multiple results - filtered array",
			data:       []byte(`[1, 2, 3, 4, 5]`),
			expression: `.[] | select(. > 2)`,
			want:       []any{float64(3), float64(4), float64(5)},
			wantErr:    false,
		},
		{
			name:       "multiple results - object values",
			data:       []byte(`{"a": 1, "b": 2, "c": 3}`),
			expression: `.[]`,
			want:       []any{float64(1), float64(2), float64(3)},
			wantErr:    false,
		},
		{
			name:       "multiple results - complex filter",
			data:       []byte(`[{"name": "alice", "age": 30}, {"name": "bob", "age": 25}, {"name": "charlie", "age": 35}]`),
			expression: `.[] | select(.age >= 30) | .name`,
			want:       []any{"alice", "charlie"},
			wantErr:    false,
		},
		{
			name:       "multiple results - transformation",
			data:       []byte(`[{"x": 1}, {"x": 2}, {"x": 3}]`),
			expression: `.[].x`,
			want:       []any{float64(1), float64(2), float64(3)},
			wantErr:    false,
		},

		// Error cases - Invalid JSON
		{
			name:        "error - invalid JSON",
			data:        []byte(`{invalid json}`),
			expression:  `.`,
			want:        nil,
			wantErr:     true,
			errContains: "invalid JSON",
		},
		{
			name:        "error - empty data",
			data:        []byte(``),
			expression:  `.`,
			want:        nil,
			wantErr:     true,
			errContains: "invalid JSON",
		},
		{
			name:        "error - malformed JSON",
			data:        []byte(`{"key": "value"`),
			expression:  `.`,
			want:        nil,
			wantErr:     true,
			errContains: "invalid JSON",
		},

		// Error cases - Invalid jq expression
		{
			name:        "error - invalid jq syntax",
			data:        []byte(`{"name": "test"}`),
			expression:  `.[[`,
			want:        nil,
			wantErr:     true,
			errContains: "invalid jq expression",
		},
		{
			name:        "error - unclosed bracket",
			data:        []byte(`[1, 2, 3]`),
			expression:  `.[`,
			want:        nil,
			wantErr:     true,
			errContains: "invalid jq expression",
		},
		{
			name:        "error - invalid function",
			data:        []byte(`{"value": 10}`),
			expression:  `invalidfunction()`,
			want:        nil,
			wantErr:     true,
			errContains: "invalid jq expression",
		},

		// Edge cases
		{
			name:       "edge case - null value",
			data:       []byte(`null`),
			expression: `.`,
			want:       nil,
			wantErr:    false,
		},
		{
			name:       "edge case - empty array",
			data:       []byte(`[]`),
			expression: `.`,
			want:       []any{},
			wantErr:    false,
		},
		{
			name:       "edge case - empty object",
			data:       []byte(`{}`),
			expression: `.`,
			want:       map[string]any{},
			wantErr:    false,
		},
		{
			name:       "edge case - number",
			data:       []byte(`42`),
			expression: `. * 2`,
			want:       float64(84),
			wantErr:    false,
		},
		{
			name:       "edge case - string",
			data:       []byte(`"hello"`),
			expression: `.`,
			want:       "hello",
			wantErr:    false,
		},
		{
			name:       "edge case - boolean",
			data:       []byte(`true`),
			expression: `.`,
			want:       true,
			wantErr:    false,
		},
		{
			name:       "edge case - deeply nested",
			data:       []byte(`{"a": {"b": {"c": {"d": "deep"}}}}`),
			expression: `.a.b.c.d`,
			want:       "deep",
			wantErr:    false,
		},

		// Practical examples matching MCP use cases
		{
			name:       "practical - extract status from API response",
			data:       []byte(`{"response": {"status": 200, "body": {"message": "ok"}}}`),
			expression: `.response.status`,
			want:       float64(200),
			wantErr:    false,
		},
		{
			name:       "practical - extract all IDs from list",
			data:       []byte(`{"items": [{"id": 1, "name": "a"}, {"id": 2, "name": "b"}]}`),
			expression: `.items[].id`,
			want:       []any{float64(1), float64(2)},
			wantErr:    false,
		},
		{
			name:       "practical - check if field exists and has value",
			data:       []byte(`{"data": {"complete": true, "count": 5}}`),
			expression: `.data.complete`,
			want:       true,
			wantErr:    false,
		},
		{
			name:       "practical - extract error messages",
			data:       []byte(`{"errors": [{"code": "E001", "message": "fail1"}, {"code": "E002", "message": "fail2"}]}`),
			expression: `.errors[].message`,
			want:       []any{"fail1", "fail2"},
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Apply(tt.data, tt.expression)

			// Check error expectation
			if (err != nil) != tt.wantErr {
				t.Errorf("Apply() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			// If expecting error, check error message contains expected substring
			if tt.wantErr && err != nil && tt.errContains != "" {
				if !contains(err.Error(), tt.errContains) {
					t.Errorf("Apply() error = %v, want error containing %q", err, tt.errContains)
				}
				return
			}

			// For nil results, check explicitly
			if tt.want == nil && got == nil {
				return
			}

			// Compare results using deep equal
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Apply() = %v (type %T), want %v (type %T)", got, got, tt.want, tt.want)
			}
		})
	}
}

// TestApplyDeterministic ensures the same input always produces the same output
func TestApplyDeterministic(t *testing.T) {
	data := []byte(`{"items": [1, 2, 3, 4, 5]}`)
	expression := `.items[] | select(. > 2)`

	// Run the same query multiple times
	results := make([]any, 5)
	for i := 0; i < 5; i++ {
		got, err := Apply(data, expression)
		if err != nil {
			t.Fatalf("Apply() unexpected error: %v", err)
		}
		results[i] = got
	}

	// All results should be identical
	for i := 1; i < len(results); i++ {
		if !reflect.DeepEqual(results[0], results[i]) {
			t.Errorf("Apply() not deterministic: run 0 = %v, run %d = %v", results[0], i, results[i])
		}
	}
}

// TestApplyComplexJQExpressions tests more advanced jq features
func TestApplyComplexJQExpressions(t *testing.T) {
	tests := []struct {
		name       string
		data       []byte
		expression string
		want       any
		wantErr    bool
	}{
		{
			name:       "complex - has function",
			data:       []byte(`{"a": 1, "b": 2}`),
			expression: `has("a")`,
			want:       true,
			wantErr:    false,
		},
		{
			name:       "complex - type function",
			data:       []byte(`{"value": [1, 2, 3]}`),
			expression: `.value | type`,
			want:       "array",
			wantErr:    false,
		},
		{
			name:       "complex - recursive descent",
			data:       []byte(`{"a": {"b": 1}, "c": {"b": 2}}`),
			expression: `.. | .b? // empty`,
			want:       []any{float64(1), float64(2)},
			wantErr:    false,
		},
		{
			name:       "complex - select with multiple conditions",
			data:       []byte(`[{"x": 1, "y": 2}, {"x": 3, "y": 4}, {"x": 5, "y": 6}]`),
			expression: `.[] | select(.x > 1 and .y < 6)`,
			want:       map[string]any{"x": float64(3), "y": float64(4)}, // Single result, not array
			wantErr:    false,
		},
		{
			name:       "complex - construct new object",
			data:       []byte(`{"first": "John", "last": "Doe", "age": 30}`),
			expression: `{name: (.first + " " + .last), age: .age}`,
			want:       map[string]any{"name": "John Doe", "age": float64(30)},
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Apply(tt.data, tt.expression)
			if (err != nil) != tt.wantErr {
				t.Errorf("Apply() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Apply() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsAt(s, substr))
}

func containsAt(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
