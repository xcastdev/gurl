package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// TempFileManager handles temporary file creation and cleanup for CLI mode
type TempFileManager struct {
	tempDir string
	files   []string
}

// NewTempFileManager creates a new temp file manager
func NewTempFileManager() (*TempFileManager, error) {
	tempDir := filepath.Join(os.TempDir(), "gurl")
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		return nil, fmt.Errorf("creating temp directory: %w", err)
	}

	return &TempFileManager{
		tempDir: tempDir,
		files:   make([]string, 0),
	}, nil
}

// SaveResponse saves a full response to a temp file and returns the path
func (t *TempFileManager) SaveResponse(data []byte) (string, error) {
	// Generate random file ID
	id, err := generateRandomID()
	if err != nil {
		return "", fmt.Errorf("generating file ID: %w", err)
	}

	filename := fmt.Sprintf("response_%s.json", id)
	filepath := filepath.Join(t.tempDir, filename)

	// Write file with restrictive permissions
	if err := os.WriteFile(filepath, data, 0600); err != nil {
		return "", fmt.Errorf("writing temp file: %w", err)
	}

	// Track file for cleanup
	t.files = append(t.files, filepath)

	return filepath, nil
}

// Cleanup removes all temporary files and the temp directory
func (t *TempFileManager) Cleanup() error {
	// Remove individual files
	for _, file := range t.files {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			// Log but don't fail on individual file removal errors
			fmt.Fprintf(os.Stderr, "Warning: failed to remove temp file %s: %v\n", file, err)
		}
	}

	// Try to remove the directory (will fail if not empty, which is fine)
	if err := os.Remove(t.tempDir); err != nil && !os.IsNotExist(err) {
		// Ignore errors for directory removal - it may contain files from other processes
	}

	return nil
}

// generateRandomID generates a random ID for temp files
func generateRandomID() (string, error) {
	bytes := make([]byte, 8) // 8 bytes = 16 hex chars
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
