package truncate

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
)

// CSVTruncator implements truncation for CSV content.
// It keeps the header row plus as many data rows as fit within the size limit.
type CSVTruncator struct{}

// Truncate extracts CSV header and rows that fit within maxSize.
// Returns structured JSON representation of the CSV data.
func (t *CSVTruncator) Truncate(data []byte, maxSize int) (*Result, error) {
	maxSize = ValidateMaxSize(maxSize)

	// Parse CSV
	reader := csv.NewReader(bytes.NewReader(data))
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true

	records, err := reader.ReadAll()
	if err != nil {
		// Fall back to text truncation for invalid CSV
		return (&TextTruncator{}).Truncate(data, maxSize)
	}

	if len(records) == 0 {
		return &Result{
			Data:         []byte("[]"),
			Truncated:    false,
			OriginalSize: len(data),
			Strategy:     "csv_empty",
		}, nil
	}

	// Extract header and rows that fit
	header := records[0]
	kept := [][]string{}

	// Reserve space for metadata (~200 bytes)
	budget := maxSize - 200
	size := estimateCSVRowSize(header)

	// Keep rows that fit
	for i := 1; i < len(records); i++ {
		rowSize := estimateCSVRowSize(records[i])
		if size+rowSize > budget {
			break
		}
		kept = append(kept, records[i])
		size += rowSize
	}

	// Build result structure
	result := map[string]any{
		"__format":    "csv_extracted",
		"headers":     header,
		"rows":        kept,
		"rows_shown":  len(kept),
		"rows_total":  len(records) - 1, // Exclude header from count
		"__truncated": len(kept) < len(records)-1,
	}

	// Marshal to JSON
	output, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}

	// If still too large, reduce rows
	if len(output) > maxSize {
		// Keep fewer rows
		maxRows := len(kept) / 2
		if maxRows < 1 {
			maxRows = 1
		}
		result["rows"] = kept[:maxRows]
		result["rows_shown"] = maxRows
		output, _ = json.Marshal(result)
	}

	return &Result{
		Data:         output,
		Truncated:    len(kept) < len(records)-1,
		OriginalSize: len(data),
		Strategy:     "csv_extract",
	}, nil
}

// estimateCSVRowSize estimates the JSON-encoded size of a CSV row.
func estimateCSVRowSize(row []string) int {
	size := 2 // []
	for _, field := range row {
		// Account for quotes and comma
		size += len(field) + 4
	}
	return size
}
