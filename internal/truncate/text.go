package truncate

import (
	"bytes"
	"unicode/utf8"
)

// TextTruncator implements line-aware truncation for plain text content.
// It truncates at line boundaries to avoid breaking mid-line.
type TextTruncator struct{}

// Truncate performs line-aware text truncation.
// It attempts to truncate at line boundaries and adds a truncation marker.
func (t *TextTruncator) Truncate(data []byte, maxSize int) (*Result, error) {
	maxSize = ValidateMaxSize(maxSize)

	if len(data) <= maxSize {
		return &Result{
			Data:         data,
			Truncated:    false,
			OriginalSize: len(data),
			Strategy:     "text_passthrough",
		}, nil
	}

	// Reserve space for truncation marker
	marker := []byte("\n...[truncated]")
	budget := maxSize - len(marker)

	if budget < 0 {
		budget = maxSize
		marker = []byte("...")
	}

	// Find the last newline before the budget
	truncPoint := t.findLineBreak(data, budget)

	// Build result
	result := make([]byte, 0, truncPoint+len(marker))
	result = append(result, data[:truncPoint]...)
	result = append(result, marker...)

	return &Result{
		Data:         result,
		Truncated:    true,
		OriginalSize: len(data),
		Strategy:     "text_line_aware",
	}, nil
}

// findLineBreak finds the best point to truncate at a line boundary.
// Returns the position just after the last complete line that fits in budget.
func (t *TextTruncator) findLineBreak(data []byte, budget int) int {
	if budget >= len(data) {
		return len(data)
	}

	// Ensure budget doesn't exceed data length
	if budget > len(data) {
		budget = len(data)
	}

	// Make sure we don't cut in the middle of a UTF-8 character
	for budget > 0 && budget < len(data) && !utf8.RuneStart(data[budget]) {
		budget--
	}

	// Find last newline before budget
	lastNewline := bytes.LastIndexByte(data[:budget], '\n')

	if lastNewline > 0 {
		// Truncate after the newline
		return lastNewline + 1
	}

	// No newline found, truncate at the last complete UTF-8 character
	return budget
}
