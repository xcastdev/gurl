package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// NewRootCommand creates the root command for gurl CLI
func NewRootCommand() *cobra.Command {
	flags := &RequestFlags{}

	rootCmd := &cobra.Command{
		Use:   "gurl [url]",
		Short: "HTTP client for humans and agents",
		Long: `gurl is a modern HTTP client designed for automation, structured output, and AI agent workflows.

Features:
  - Smart timeouts to prevent hanging
  - Structured JSON output with deterministic schemas
  - Content-aware response truncation
  - jq filtering support
  - MCP (Model Context Protocol) server mode`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// If no args provided, show help
			if len(args) == 0 {
				return cmd.Help()
			}

			// Default to GET request
			return ExecuteRequest(cmd, args, "GET", flags)
		},
		SilenceUsage:  true, // Don't show usage on errors
		SilenceErrors: true, // We'll handle errors ourselves
	}

	// Add request flags to root command
	AddRequestFlags(rootCmd, flags)

	// Add subcommands
	rootCmd.AddCommand(NewRequestCommand("GET"))
	rootCmd.AddCommand(NewRequestCommand("POST"))
	rootCmd.AddCommand(NewRequestCommand("PUT"))
	rootCmd.AddCommand(NewRequestCommand("PATCH"))
	rootCmd.AddCommand(NewRequestCommand("DELETE"))
	rootCmd.AddCommand(NewRequestCommand("HEAD"))

	// Add run command (execute from YAML file)
	rootCmd.AddCommand(NewRunCommand())

	// Add mcp command (with serve subcommand)
	rootCmd.AddCommand(NewMCPCommand())

	// Add version command
	rootCmd.AddCommand(NewVersionCommand())

	return rootCmd
}

// Execute runs the root command and handles exit codes
func Execute() {
	rootCmd := NewRootCommand()

	if err := rootCmd.Execute(); err != nil {
		// Check if it's an ExitError with a specific code
		if exitErr, ok := err.(*ExitError); ok {
			if exitErr.Err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", exitErr.Err)
			}
			os.Exit(exitErr.Code)
		}

		// General error
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(ExitGeneralError)
	}
}
