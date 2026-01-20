package output

import (
	"fmt"

	"github.com/opencode-mit/gurl/internal/http"
)

// QuietFormatter suppresses all output except errors
// This is useful for scripting where you only care about success/failure
type QuietFormatter struct{}

// Format returns empty output for successful responses, errors for failures
func (f *QuietFormatter) Format(response *http.Response) ([]byte, error) {
	if response == nil {
		return nil, fmt.Errorf("response is nil")
	}

	// Only output if there's an error
	if response.HasError() {
		return []byte(fmt.Sprintf("Error: %s - %s", response.Error.Code, response.Error.Message)), nil
	}

	// Suppress output for successful responses
	return []byte{}, nil
}
