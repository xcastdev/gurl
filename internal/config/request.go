package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoadRequestDefinition reads a YAML file, expands environment variables,
// and unmarshals it into a RequestDefinition.
//
// Environment variables are expanded using ${VAR} or $VAR syntax.
// If a variable is not set, it expands to an empty string.
//
// Returns an error if:
//   - File cannot be read
//   - YAML is invalid
//   - Required fields are missing
func LoadRequestDefinition(path string) (*RequestDefinition, error) {
	// Read the file
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Expand environment variables
	expanded := os.ExpandEnv(string(data))

	// Unmarshal YAML
	var def RequestDefinition
	if err := yaml.Unmarshal([]byte(expanded), &def); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}

	// Validate required fields
	if err := validateDefinition(&def); err != nil {
		return nil, err
	}

	// Apply defaults
	applyDefaults(&def)

	return &def, nil
}

// validateDefinition checks that required fields are present and valid.
func validateDefinition(def *RequestDefinition) error {
	// URL is required
	if def.URL == "" {
		return fmt.Errorf("validation error: 'url' is required")
	}

	// Method defaults to GET if not specified, but must be valid if specified
	if def.Method != "" {
		method := strings.ToUpper(def.Method)
		validMethods := map[string]bool{
			"GET": true, "POST": true, "PUT": true, "PATCH": true,
			"DELETE": true, "HEAD": true, "OPTIONS": true,
		}
		if !validMethods[method] {
			return fmt.Errorf("validation error: invalid method '%s' (must be GET, POST, PUT, PATCH, DELETE, HEAD, or OPTIONS)", def.Method)
		}
	}

	// Validate timeout format if specified
	if def.Options.Timeout != "" {
		if !isValidDuration(def.Options.Timeout) {
			return fmt.Errorf("validation error: invalid timeout format '%s' (use format like '10s', '500ms', '1m')", def.Options.Timeout)
		}
	}

	// Validate retry is non-negative
	if def.Options.Retry < 0 {
		return fmt.Errorf("validation error: retry count cannot be negative (got %d)", def.Options.Retry)
	}

	// Validate max_size is non-negative
	if def.Options.MaxSize < 0 {
		return fmt.Errorf("validation error: max_size cannot be negative (got %d)", def.Options.MaxSize)
	}

	return nil
}

// applyDefaults sets default values for optional fields.
func applyDefaults(def *RequestDefinition) {
	// Default method to GET
	if def.Method == "" {
		def.Method = "GET"
	} else {
		// Normalize to uppercase
		def.Method = strings.ToUpper(def.Method)
	}

	// Initialize maps if nil to avoid nil pointer issues
	if def.Headers == nil {
		def.Headers = make(map[string]string)
	}
	if def.Query == nil {
		def.Query = make(map[string]string)
	}
}

// isValidDuration checks if a string is a valid Go duration format.
// Valid units: ns, us/µs, ms, s, m, h
func isValidDuration(s string) bool {
	if s == "" {
		return false
	}

	// Simple validation: must end with a valid unit
	validSuffixes := []string{"ns", "us", "µs", "ms", "s", "m", "h"}
	for _, suffix := range validSuffixes {
		if strings.HasSuffix(s, suffix) {
			// Check that there's something before the suffix
			prefix := strings.TrimSuffix(s, suffix)
			if len(prefix) > 0 {
				// Could be more strict and parse as number, but time.ParseDuration
				// will catch detailed errors later
				return true
			}
		}
	}
	return false
}
