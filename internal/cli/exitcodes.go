// Package cli provides the command-line interface for gurl.
package cli

// Exit codes as per AGENTS.md and PLAN.md Phase 4.4
const (
	// ExitSuccess indicates successful operation
	ExitSuccess = 0

	// ExitGeneralError indicates a general error
	ExitGeneralError = 1

	// ExitInvalidArgs indicates invalid command-line arguments
	ExitInvalidArgs = 2

	// ExitNetworkError indicates a network error (DNS, connection refused, etc.)
	ExitNetworkError = 3

	// ExitTimeout indicates a request timeout
	ExitTimeout = 4

	// ExitTLSError indicates a TLS/SSL error
	ExitTLSError = 5

	// ExitHTTP4xx indicates an HTTP 4xx client error response
	ExitHTTP4xx = 10

	// ExitHTTP5xx indicates an HTTP 5xx server error response
	ExitHTTP5xx = 11
)

// GetExitCode determines the appropriate exit code from an HTTP response
func GetExitCode(resp interface{}, err error) int {
	// Import http package types locally to avoid import cycle
	type response interface {
		IsClientError() bool
		IsServerError() bool
		HasError() bool
	}

	type errorMeta interface {
		GetCode() string
	}

	// Check for general errors first
	if err != nil {
		return classifyError(err)
	}

	// Check response status if available
	if r, ok := resp.(response); ok {
		if r.HasError() {
			// Response has error metadata - classify it
			return ExitGeneralError
		}
		if r.IsClientError() {
			return ExitHTTP4xx
		}
		if r.IsServerError() {
			return ExitHTTP5xx
		}
	}

	return ExitSuccess
}

// classifyError categorizes errors to appropriate exit codes
func classifyError(err error) int {
	if err == nil {
		return ExitSuccess
	}

	errStr := err.Error()

	// Check for timeout errors
	if contains(errStr, "timeout") || contains(errStr, "deadline exceeded") {
		return ExitTimeout
	}

	// Check for TLS errors
	if contains(errStr, "tls") || contains(errStr, "certificate") || contains(errStr, "x509") {
		return ExitTLSError
	}

	// Check for network errors
	if contains(errStr, "connection refused") ||
		contains(errStr, "no such host") ||
		contains(errStr, "network") ||
		contains(errStr, "dns") {
		return ExitNetworkError
	}

	// Check for argument errors
	if contains(errStr, "invalid") || contains(errStr, "required") {
		return ExitInvalidArgs
	}

	return ExitGeneralError
}

// contains checks if a string contains a substring (case-insensitive)
func contains(s, substr string) bool {
	// Simple case-insensitive substring check
	sLower := toLower(s)
	substrLower := toLower(substr)

	for i := 0; i <= len(sLower)-len(substrLower); i++ {
		if sLower[i:i+len(substrLower)] == substrLower {
			return true
		}
	}
	return false
}

// toLower converts a string to lowercase
func toLower(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + ('a' - 'A')
		} else {
			result[i] = c
		}
	}
	return string(result)
}
