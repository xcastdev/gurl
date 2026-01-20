package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/opencode-mit/gurl/internal/config"
	"github.com/spf13/cobra"
)

// NewRunCommand creates the run command for executing requests from YAML files
func NewRunCommand() *cobra.Command {
	flags := &RequestFlags{}

	cmd := &cobra.Command{
		Use:   "run <file.yaml> [flags]",
		Short: "Execute HTTP request from YAML definition file",
		Long: `Execute an HTTP request defined in a YAML file.

The YAML file defines the request method, URL, headers, body, and options.
CLI flags override values from the YAML file when both are specified.

Example YAML format:

  method: POST
  url: https://api.example.com/items
  headers:
    Authorization: Bearer ${TOKEN}
    Content-Type: application/json
  body:
    name: example
    tags:
      - test
  options:
    timeout: 10s
    retry: 3
    max_size: 100000

Environment variables in the YAML file are expanded using ${VAR} syntax.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFromYAML(args[0], flags)
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	// Add all standard request flags
	// CLI flags will override YAML values when specified
	AddRequestFlags(cmd, flags)

	return cmd
}

// runFromYAML loads a YAML request definition and executes it
func runFromYAML(yamlPath string, cliFlags *RequestFlags) error {
	// Load request definition from YAML
	def, err := config.LoadRequestDefinition(yamlPath)
	if err != nil {
		return &ExitError{
			Code: ExitInvalidArgs,
			Err:  fmt.Errorf("loading YAML definition: %w", err),
		}
	}

	// Merge YAML definition with CLI flags
	// CLI flags take precedence over YAML values
	mergedFlags, err := mergeYAMLWithFlags(def, cliFlags)
	if err != nil {
		return &ExitError{
			Code: ExitInvalidArgs,
			Err:  fmt.Errorf("merging configuration: %w", err),
		}
	}

	// Execute the request using the standard request logic
	// We pass the URL as an argument since ExecuteRequest expects it
	return ExecuteRequest(nil, []string{def.URL}, def.Method, mergedFlags)
}

// mergeYAMLWithFlags merges YAML definition with CLI flags.
// CLI flags take precedence when both are specified.
func mergeYAMLWithFlags(def *config.RequestDefinition, cliFlags *RequestFlags) (*RequestFlags, error) {
	merged := &RequestFlags{
		// Start with YAML values
		Method:  def.Method,
		Headers: convertHeadersToSlice(def.Headers),
		Query:   convertQueryToSlice(def.Query),
	}

	// Handle body from YAML
	if def.Body != nil {
		// Check if body is already a string
		if bodyStr, ok := def.Body.(string); ok {
			merged.Data = bodyStr
		} else {
			// For structured data (maps, slices), treat as JSON
			merged.JSON = convertBodyToJSON(def.Body)
		}
	}

	// Merge options from YAML
	if def.Options.Timeout != "" {
		duration, err := time.ParseDuration(def.Options.Timeout)
		if err != nil {
			return nil, fmt.Errorf("invalid timeout in YAML: %w", err)
		}
		merged.Timeout = duration
	}

	if def.Options.Retry > 0 {
		merged.Retry = def.Options.Retry
	}

	if def.Options.FollowRedirects != nil {
		merged.FollowRedirects = *def.Options.FollowRedirects
	} else {
		// Default to true
		merged.FollowRedirects = true
	}

	if def.Options.MaxSize > 0 {
		merged.MaxSize = def.Options.MaxSize
	}

	if def.Options.Extract != "" {
		merged.Extract = def.Options.Extract
	}

	if def.Options.SaveTo != "" {
		merged.SaveTo = def.Options.SaveTo
	}

	// Override with CLI flags if they were explicitly set
	// We need to check if the flag was actually set by the user
	// For now, we'll use a simple heuristic: non-zero/non-empty values override

	if cliFlags.Method != "" && cliFlags.Method != "GET" {
		merged.Method = cliFlags.Method
	}

	if len(cliFlags.Headers) > 0 {
		// Append CLI headers to YAML headers
		merged.Headers = append(merged.Headers, cliFlags.Headers...)
	}

	if len(cliFlags.Query) > 0 {
		// Append CLI query params to YAML query params
		merged.Query = append(merged.Query, cliFlags.Query...)
	}

	if cliFlags.Data != "" {
		merged.Data = cliFlags.Data
		merged.JSON = "" // Data overrides JSON
	}

	if cliFlags.JSON != "" {
		merged.JSON = cliFlags.JSON
		merged.Data = "" // JSON overrides Data
	}

	if cliFlags.OutputPath != "" {
		merged.OutputPath = cliFlags.OutputPath
	}

	if cliFlags.Pretty {
		merged.Pretty = cliFlags.Pretty
	}

	if cliFlags.Raw {
		merged.Raw = cliFlags.Raw
	}

	if cliFlags.Quiet {
		merged.Quiet = cliFlags.Quiet
	}

	// Override behavior flags only if explicitly set
	// (we check against defaults to determine if user set them)
	if cliFlags.MaxRedirects != 10 {
		merged.MaxRedirects = cliFlags.MaxRedirects
	} else {
		merged.MaxRedirects = 10
	}

	if cliFlags.Insecure {
		merged.Insecure = cliFlags.Insecure
	}

	if cliFlags.Timeout != 60*time.Second && cliFlags.Timeout != 0 {
		merged.Timeout = cliFlags.Timeout
	} else if merged.Timeout == 0 {
		merged.Timeout = 60 * time.Second
	}

	if cliFlags.ConnectTimeout != 10*time.Second && cliFlags.ConnectTimeout != 0 {
		merged.ConnectTimeout = cliFlags.ConnectTimeout
	} else {
		merged.ConnectTimeout = 10 * time.Second
	}

	if cliFlags.Retry != 0 {
		merged.Retry = cliFlags.Retry
	}

	if cliFlags.MaxSize != 0 {
		merged.MaxSize = cliFlags.MaxSize
	}

	if cliFlags.SaveTo != "" {
		merged.SaveTo = cliFlags.SaveTo
	}

	if cliFlags.Extract != "" {
		merged.Extract = cliFlags.Extract
	}

	return merged, nil
}

// convertHeadersToSlice converts a map of headers to a slice of "Key: Value" strings
func convertHeadersToSlice(headers map[string]string) []string {
	if len(headers) == 0 {
		return nil
	}

	result := make([]string, 0, len(headers))
	for key, value := range headers {
		result = append(result, fmt.Sprintf("%s: %s", key, value))
	}
	return result
}

// convertQueryToSlice converts a map of query parameters to a slice of "key=value" strings
func convertQueryToSlice(query map[string]string) []string {
	if len(query) == 0 {
		return nil
	}

	result := make([]string, 0, len(query))
	for key, value := range query {
		// URL-encode the value
		result = append(result, fmt.Sprintf("%s=%s", key, url.QueryEscape(value)))
	}
	return result
}

// convertBodyToJSON converts a body value to a JSON string
// This marshals structured YAML body data into JSON format
func convertBodyToJSON(body any) string {
	jsonBytes, err := json.Marshal(body)
	if err != nil {
		// If we can't marshal it, return empty string
		// The error will be caught later when building the request
		return ""
	}
	return string(jsonBytes)
}
