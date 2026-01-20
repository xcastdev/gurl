package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/opencode-mit/gurl/internal/http"
	"github.com/opencode-mit/gurl/internal/jq"
	"github.com/opencode-mit/gurl/internal/output"
	"github.com/opencode-mit/gurl/internal/truncate"
	"github.com/spf13/cobra"
)

// ExecuteRequest performs an HTTP request and handles output
func ExecuteRequest(cmd *cobra.Command, args []string, method string, flags *RequestFlags) error {
	// Get URL from args
	if len(args) == 0 {
		return fmt.Errorf("URL is required")
	}
	urlStr := args[0]

	// Build request
	req, err := flags.BuildRequest(method, urlStr)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}

	// Create HTTP client
	clientOpts := flags.BuildClientOptions()
	client := http.NewClient(clientOpts)

	// Execute request
	ctx := context.Background()
	resp, err := client.Do(ctx, req)
	if err != nil {
		// Still have a response object with error metadata
		return outputResponse(resp, flags, err)
	}

	// Parse response body based on content type
	if err := resp.ParseBody(); err != nil {
		return fmt.Errorf("parsing response body: %w", err)
	}

	// Apply jq extraction if specified
	if flags.Extract != "" {
		if err := applyJQExtraction(resp, flags.Extract); err != nil {
			return fmt.Errorf("jq extraction failed: %w", err)
		}
	}

	// Handle truncation and temp files
	if err := handleTruncation(resp, flags); err != nil {
		return fmt.Errorf("handling truncation: %w", err)
	}

	// Output response
	return outputResponse(resp, flags, nil)
}

// applyJQExtraction applies a jq expression to the response body
func applyJQExtraction(resp *http.Response, expression string) error {
	// Marshal body to JSON
	bodyBytes, err := json.Marshal(resp.Response.Body)
	if err != nil {
		return fmt.Errorf("marshaling body for jq: %w", err)
	}

	// Apply jq expression
	result, err := jq.Apply(bodyBytes, expression)
	if err != nil {
		return err
	}

	// Replace body with extracted data
	resp.Response.Body = result

	return nil
}

// handleTruncation applies truncation logic and saves full response if needed
func handleTruncation(resp *http.Response, flags *RequestFlags) error {
	maxSize := flags.ValidateMaxSize()

	// If SaveTo is specified, save the full response
	if flags.SaveTo != "" {
		bodyBytes, err := json.Marshal(resp.Response.Body)
		if err != nil {
			return fmt.Errorf("marshaling body for save: %w", err)
		}

		if err := os.WriteFile(flags.SaveTo, bodyBytes, 0644); err != nil {
			return fmt.Errorf("saving full response: %w", err)
		}

		// Update response metadata
		resp.Size.FullResponsePath = flags.SaveTo
	}

	// Marshal current body to check size
	bodyBytes, err := json.Marshal(resp.Response.Body)
	if err != nil {
		return fmt.Errorf("marshaling body: %w", err)
	}

	// Check if truncation is needed
	if len(bodyBytes) <= maxSize {
		resp.Size.BodyBytes = len(bodyBytes)
		resp.Size.OriginalBytes = len(bodyBytes)
		resp.Size.Truncated = false
		return nil
	}

	// Get content type for appropriate truncation strategy
	contentType := resp.Response.Headers["Content-Type"]
	if contentType == "" {
		contentType = resp.Response.Headers["content-type"]
	}

	// Create temp file manager if we haven't saved to a specific file
	var tempMgr *TempFileManager
	if flags.SaveTo == "" {
		tempMgr, err = NewTempFileManager()
		if err != nil {
			return fmt.Errorf("creating temp file manager: %w", err)
		}

		// Save full response to temp file
		tempPath, err := tempMgr.SaveResponse(bodyBytes)
		if err != nil {
			return fmt.Errorf("saving full response to temp: %w", err)
		}

		resp.Size.FullResponsePath = tempPath
	}

	// Apply truncation
	truncator := truncate.GetTruncator(contentType)
	result, err := truncator.Truncate(bodyBytes, maxSize)
	if err != nil {
		return fmt.Errorf("truncating response: %w", err)
	}

	// Update response with truncated body
	var truncatedBody any
	if err := json.Unmarshal(result.Data, &truncatedBody); err != nil {
		// If truncated data isn't valid JSON, keep as string
		truncatedBody = string(result.Data)
	}

	resp.Response.Body = truncatedBody
	resp.Size.BodyBytes = len(result.Data)
	resp.Size.OriginalBytes = result.OriginalSize
	resp.Size.Truncated = result.Truncated
	resp.Size.Strategy = result.Strategy

	return nil
}

// outputResponse formats and outputs the response
func outputResponse(resp *http.Response, flags *RequestFlags, execErr error) error {
	// Build output configuration
	outputConfig, err := flags.BuildOutputConfig()
	if err != nil {
		return fmt.Errorf("building output config: %w", err)
	}

	// Handle --output flag for raw body output
	if flags.OutputPath != "" && flags.Raw {
		// For raw mode, write body directly to file
		var bodyBytes []byte
		switch v := resp.Response.Body.(type) {
		case []byte:
			bodyBytes = v
		case string:
			bodyBytes = []byte(v)
		default:
			bodyBytes, _ = json.Marshal(v)
		}

		if err := os.WriteFile(flags.OutputPath, bodyBytes, 0644); err != nil {
			return fmt.Errorf("writing output file: %w", err)
		}

		// In quiet mode or when writing to file, don't write to stdout
		if flags.Quiet {
			return determineExitError(resp, execErr)
		}
	}

	// Write formatted output
	if err := output.Write(resp, outputConfig, os.Stdout); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	// Determine exit code
	return determineExitError(resp, execErr)
}

// determineExitError returns an appropriate error for exit code handling
func determineExitError(resp *http.Response, execErr error) error {
	// If there was an execution error, classify it
	if execErr != nil {
		exitCode := classifyError(execErr)
		if exitCode != ExitSuccess {
			return &ExitError{Code: exitCode, Err: execErr}
		}
	}

	// Check response status for error codes
	if resp != nil {
		if resp.IsClientError() {
			return &ExitError{Code: ExitHTTP4xx}
		}
		if resp.IsServerError() {
			return &ExitError{Code: ExitHTTP5xx}
		}
		if resp.HasError() {
			// Response has error metadata
			code := ExitGeneralError
			if resp.Error != nil {
				code = classifyErrorCode(resp.Error.Code)
			}
			return &ExitError{Code: code, Err: fmt.Errorf("%s", resp.Error.Message)}
		}
	}

	return nil
}

// classifyErrorCode maps error codes to exit codes
func classifyErrorCode(errCode string) int {
	switch errCode {
	case "timeout":
		return ExitTimeout
	case "network", "dns":
		return ExitNetworkError
	case "tls", "certificate":
		return ExitTLSError
	default:
		return ExitGeneralError
	}
}

// ExitError wraps an error with an exit code
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit code %d", e.Code)
}

// NewRequestCommand creates an HTTP request command
func NewRequestCommand(method string) *cobra.Command {
	flags := &RequestFlags{}

	cmd := &cobra.Command{
		Use:   fmt.Sprintf("%s <url>", toLowerMethod(method)),
		Short: fmt.Sprintf("Make %s request", method),
		Long:  fmt.Sprintf("Make an HTTP %s request to the specified URL", method),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return ExecuteRequest(cmd, args, method, flags)
		},
	}

	AddRequestFlags(cmd, flags)

	return cmd
}

// toLowerMethod converts HTTP method to lowercase for command names
func toLowerMethod(method string) string {
	result := make([]byte, len(method))
	for i := 0; i < len(method); i++ {
		c := method[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + ('a' - 'A')
		} else {
			result[i] = c
		}
	}
	return string(result)
}
