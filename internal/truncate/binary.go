package truncate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
)

// BinaryTruncator handles binary/unknown content types.
// Instead of returning binary data, it returns metadata only.
type BinaryTruncator struct{}

// Truncate returns metadata about binary content instead of the content itself.
// This is safe for LLM contexts and prevents binary data from corrupting output.
func (t *BinaryTruncator) Truncate(data []byte, maxSize int) (*Result, error) {
	maxSize = ValidateMaxSize(maxSize)

	// Compute hash
	hash := sha256.Sum256(data)
	hashStr := hex.EncodeToString(hash[:])

	// Detect content type
	contentType := http.DetectContentType(data)

	// Build metadata
	metadata := map[string]any{
		"__format":      "binary_metadata",
		"size_bytes":    len(data),
		"sha256":        hashStr,
		"detected_type": contentType,
		"__truncated":   true,
		"__message":     "Binary content replaced with metadata",
	}

	// Add preview of first few bytes if small enough
	if len(data) > 0 {
		previewLen := 32
		if len(data) < previewLen {
			previewLen = len(data)
		}

		preview := make([]byte, previewLen)
		copy(preview, data[:previewLen])

		metadata["preview_hex"] = hex.EncodeToString(preview)
		metadata["preview_bytes"] = previewLen
	}

	// Marshal to JSON
	result, err := json.Marshal(metadata)
	if err != nil {
		return nil, err
	}

	return &Result{
		Data:         result,
		Truncated:    true,
		OriginalSize: len(data),
		Strategy:     "binary_metadata",
	}, nil
}
