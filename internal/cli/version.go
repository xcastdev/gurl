package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Version is the application version (set via ldflags during build)
var Version = "dev"

// NewVersionCommand creates the version command
func NewVersionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Long:  "Print the version number of gurl",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("gurl version %s\n", Version)
		},
	}

	return cmd
}
