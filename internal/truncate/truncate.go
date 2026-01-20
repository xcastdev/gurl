// Package truncate provides content-aware response truncation for gurl.
//
// This package implements smart truncation strategies for different content types
// to ensure responses never exceed LLM context windows while preserving structure
// and meaningful content.
package truncate

import (
	"strings"
)

// Size limits as per PLAN.md Phase 3.6
const (
	DefaultMaxSize = 50 * 1024        // 50KB - safe for LLM contexts
	MinMaxSize     = 100              // 100 bytes minimum (allow small limits for testing/specific use cases)
	MaxMaxSize     = 10 * 1024 * 1024 // 10MB ceiling
)

// Truncator is the interface for content-aware truncation strategies.
type Truncator interface {
	// Truncate truncates data to fit within maxSize bytes while preserving structure.
	// Returns a Result with the truncated data, metadata, and whether truncation occurred.
	//
	// Note: The returned data may slightly exceed maxSize to preserve structure
	// (e.g., to include truncation markers or complete a JSON object).
	// Implementations should make a best effort to stay close to maxSize.
	Truncate(data []byte, maxSize int) (*Result, error)
}

// Result represents the outcome of a truncation operation.
type Result struct {
	// Data is the truncated content (may be the original if no truncation was needed).
	Data []byte

	// Truncated indicates whether the content was truncated.
	Truncated bool

	// OriginalSize is the size of the original data in bytes.
	OriginalSize int

	// Strategy describes the truncation strategy used.
	Strategy string
}

// GetTruncator returns the appropriate truncator for the given content type.
// It routes based on content type to use the most appropriate truncation strategy:
//   - JSON: Smart structure-preserving truncation
//   - HTML: Meaningful content extraction
//   - CSV: Header + rows that fit
//   - XML: Structure-preserving truncation
//   - Text: Line-aware truncation
//   - Binary/Other: Metadata only
func GetTruncator(contentType string) Truncator {
	contentType = strings.ToLower(contentType)

	switch {
	case strings.Contains(contentType, "application/json"):
		return &JSONTruncator{}
	case strings.Contains(contentType, "text/html"):
		return &HTMLTruncator{}
	case strings.Contains(contentType, "text/xml"),
		strings.Contains(contentType, "application/xml"):
		return &XMLTruncator{}
	case strings.Contains(contentType, "text/csv"):
		return &CSVTruncator{}
	case strings.Contains(contentType, "text/"):
		return &TextTruncator{}
	default:
		return &BinaryTruncator{}
	}
}

// ValidateMaxSize ensures maxSize is within acceptable bounds.
// Returns a clamped value if the input is out of range.
func ValidateMaxSize(maxSize int) int {
	if maxSize < MinMaxSize {
		return MinMaxSize
	}
	if maxSize > MaxMaxSize {
		return MaxMaxSize
	}
	return maxSize
}
