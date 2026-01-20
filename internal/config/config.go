package config

// RequestDefinition represents a complete HTTP request definition loaded from YAML.
// It includes the request details (method, URL, headers, body) and execution options.
type RequestDefinition struct {
	Method  string            `yaml:"method"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers,omitempty"`
	Query   map[string]string `yaml:"query,omitempty"`
	Body    any               `yaml:"body,omitempty"`
	Options RequestOptions    `yaml:"options,omitempty"`
}

// RequestOptions contains optional configuration for request execution.
// All fields are optional and will use defaults if not specified.
type RequestOptions struct {
	Timeout         string `yaml:"timeout,omitempty"`          // e.g., "10s", "500ms"
	Retry           int    `yaml:"retry,omitempty"`            // Number of retry attempts
	FollowRedirects *bool  `yaml:"follow_redirects,omitempty"` // nil = use default (true)
	MaxSize         int    `yaml:"max_size,omitempty"`         // Max response size in bytes
	Extract         string `yaml:"extract,omitempty"`          // jq expression
	SaveTo          string `yaml:"save_to,omitempty"`          // File path to save response
}
