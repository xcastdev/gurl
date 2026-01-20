package cli

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/opencode-mit/gurl/internal/http"
	"github.com/opencode-mit/gurl/internal/output"
	"github.com/opencode-mit/gurl/internal/truncate"
	"github.com/spf13/cobra"
)

// RequestFlags holds all common request flags
type RequestFlags struct {
	// Request configuration
	Method  string
	Headers []string
	Data    string
	JSON    string
	Query   []string

	// Output configuration
	OutputPath string
	OutputType string
	Pretty     bool
	Raw        bool
	Quiet      bool

	// Behavior flags
	FollowRedirects bool
	MaxRedirects    int
	Insecure        bool
	Timeout         time.Duration
	ConnectTimeout  time.Duration
	Retry           int

	// Truncation flags
	MaxSize int
	SaveTo  string
	Extract string
}

// AddRequestFlags adds common request flags to a command
func AddRequestFlags(cmd *cobra.Command, flags *RequestFlags) {
	// Request flags
	cmd.Flags().StringVarP(&flags.Method, "method", "X", "GET", "HTTP method")
	cmd.Flags().StringArrayVarP(&flags.Headers, "header", "H", nil, "HTTP headers (can be repeated)")
	cmd.Flags().StringVarP(&flags.Data, "data", "d", "", "Request body")
	cmd.Flags().StringVar(&flags.JSON, "json", "", "JSON request body (sets Content-Type)")
	cmd.Flags().StringArrayVarP(&flags.Query, "query", "q", nil, "Query parameters (key=value)")

	// Output flags
	cmd.Flags().StringVarP(&flags.OutputPath, "output", "o", "", "Write response body to file")
	cmd.Flags().BoolVar(&flags.Pretty, "pretty", false, "Pretty-print JSON output")
	cmd.Flags().BoolVar(&flags.Raw, "raw", false, "Raw output (body only, no JSON wrapper)")
	cmd.Flags().BoolVar(&flags.Quiet, "quiet", false, "Suppress all output except errors")

	// Behavior flags
	cmd.Flags().BoolVarP(&flags.FollowRedirects, "follow", "L", true, "Follow redirects")
	cmd.Flags().IntVar(&flags.MaxRedirects, "max-redirects", 10, "Max redirects to follow")
	cmd.Flags().BoolVarP(&flags.Insecure, "insecure", "k", false, "Skip TLS verification")
	cmd.Flags().DurationVar(&flags.Timeout, "timeout", 60*time.Second, "Total request timeout")
	cmd.Flags().DurationVar(&flags.ConnectTimeout, "connect-timeout", 10*time.Second, "Connection timeout")
	cmd.Flags().IntVar(&flags.Retry, "retry", 0, "Number of retries")

	// Truncation flags
	cmd.Flags().IntVar(&flags.MaxSize, "max-size", truncate.DefaultMaxSize, "Max response size in bytes")
	cmd.Flags().StringVar(&flags.SaveTo, "save-to", "", "Save full response to file")
	cmd.Flags().StringVar(&flags.Extract, "extract", "", "jq expression to extract from response")
}

// BuildClientOptions creates HTTP client options from flags
func (f *RequestFlags) BuildClientOptions() http.ClientOptions {
	opts := http.DefaultClientOptions()

	opts.FollowRedirects = f.FollowRedirects
	opts.MaxRedirects = f.MaxRedirects
	opts.InsecureSkipTLS = f.Insecure
	opts.TotalTimeout = f.Timeout
	opts.ConnectTimeout = f.ConnectTimeout
	opts.MaxRetries = f.Retry

	return opts
}

// BuildRequest creates an HTTP request from flags
func (f *RequestFlags) BuildRequest(method, urlStr string) (*http.Request, error) {
	// Use method from flags if not provided
	if method == "" {
		method = f.Method
	}

	// Add query parameters to URL
	if len(f.Query) > 0 {
		parsedURL, err := url.Parse(urlStr)
		if err != nil {
			return nil, fmt.Errorf("invalid URL: %w", err)
		}

		q := parsedURL.Query()
		for _, param := range f.Query {
			parts := strings.SplitN(param, "=", 2)
			if len(parts) != 2 {
				return nil, fmt.Errorf("invalid query parameter format: %s (expected key=value)", param)
			}
			q.Add(parts[0], parts[1])
		}
		parsedURL.RawQuery = q.Encode()
		urlStr = parsedURL.String()
	}

	// Create request
	req := http.NewRequest(method, urlStr)

	// Add headers
	for _, header := range f.Headers {
		parts := strings.SplitN(header, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid header format: %s (expected Key: Value)", header)
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		req.WithHeader(key, value)
	}

	// Add body
	if f.JSON != "" {
		req.WithJSONBody(f.JSON)
	} else if f.Data != "" {
		req.WithBody(f.Data)
	}

	// Validate request
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid request: %w", err)
	}

	return req, nil
}

// BuildOutputConfig creates output configuration from flags
func (f *RequestFlags) BuildOutputConfig() (output.Config, error) {
	config := output.DefaultConfig()

	// Determine output type based on flags (priority order)
	if f.Quiet {
		config.Type = output.TypeQuiet
	} else if f.Raw {
		config.Type = output.TypeRaw
	} else if f.Pretty {
		config.Type = output.TypeJSONPretty
	} else {
		config.Type = output.TypeJSON
	}

	// Set output path for body output (-o flag)
	// Note: This is for the response body, not the full JSON structure
	if f.OutputPath != "" {
		config.OutputPath = f.OutputPath
	}

	return config, nil
}

// ValidateMaxSize validates and returns the max size
func (f *RequestFlags) ValidateMaxSize() int {
	return truncate.ValidateMaxSize(f.MaxSize)
}
