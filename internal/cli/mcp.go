package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/opencode-mit/gurl/internal/mcp"
	"github.com/spf13/cobra"
)

// MCPServeFlags holds configuration flags for the MCP serve command
type MCPServeFlags struct {
	IdleTimeout     time.Duration
	MaxCacheSize    int64
	MaxCacheEntries int
	CacheTTL        time.Duration
	DefaultMaxSize  int
	MaxTimeout      time.Duration
}

// NewMCPCommand creates the mcp subcommand with serve subcommand
func NewMCPCommand() *cobra.Command {
	mcpCmd := &cobra.Command{
		Use:   "mcp",
		Short: "MCP (Model Context Protocol) server operations",
		Long:  "Commands for running and managing the MCP server for agent integration",
	}

	// Add serve subcommand
	mcpCmd.AddCommand(NewMCPServeCommand())

	return mcpCmd
}

// NewMCPServeCommand creates the mcp serve command
func NewMCPServeCommand() *cobra.Command {
	flags := &MCPServeFlags{}

	cmd := &cobra.Command{
		Use:   "serve [flags]",
		Short: "Start MCP server for agent integration",
		Long: `Start the MCP (Model Context Protocol) server for agent integration.

The server communicates via JSON-RPC over stdin/stdout and provides HTTP
request tools for AI agents. It includes:
  - Smart response truncation to fit agent context windows
  - Response caching with continuation support
  - Automatic idle shutdown after inactivity
  - Safe defaults with configurable limits

The server will shut down when:
  - stdin is closed (parent process disconnected)
  - Ctrl+C is pressed
  - The idle timeout is reached`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMCPServe(flags)
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	// Add flags with defaults from PLAN.md Phase 4.2
	cmd.Flags().DurationVar(&flags.IdleTimeout, "idle-timeout", 30*time.Minute, "Idle timeout before shutdown")
	cmd.Flags().Int64Var(&flags.MaxCacheSize, "max-cache-size", 100*1024*1024, "Max cache size in bytes (default 100MB)")
	cmd.Flags().IntVar(&flags.MaxCacheEntries, "max-cache-entries", 100, "Max number of cached responses")
	cmd.Flags().DurationVar(&flags.CacheTTL, "cache-ttl", 5*time.Minute, "Cache entry time-to-live")
	cmd.Flags().IntVar(&flags.DefaultMaxSize, "default-max-size", 50*1024, "Default max response size in bytes (default 50KB)")
	cmd.Flags().DurationVar(&flags.MaxTimeout, "max-timeout", 5*time.Minute, "Maximum request timeout")

	return cmd
}

// runMCPServe executes the MCP server
func runMCPServe(flags *MCPServeFlags) error {
	// Build server configuration
	config := mcp.ServerConfig{
		IdleTimeout:     flags.IdleTimeout,
		MaxCacheSize:    flags.MaxCacheSize,
		MaxCacheEntries: flags.MaxCacheEntries,
		CacheTTL:        flags.CacheTTL,
		DefaultMaxSize:  flags.DefaultMaxSize,
		MaxTimeout:      flags.MaxTimeout,
	}

	// Create MCP server
	server := mcp.NewServer(config)

	// Set up context with cancellation for Ctrl+C handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Run signal handler in background
	go func() {
		<-sigChan
		cancel()
	}()

	// Run the server
	// Server reads from stdin and writes to stdout for JSON-RPC communication
	if err := server.Run(ctx, os.Stdin, os.Stdout); err != nil {
		// Check if it's a context cancellation (normal shutdown)
		if err == context.Canceled {
			return nil
		}
		return &ExitError{
			Code: ExitGeneralError,
			Err:  fmt.Errorf("MCP server error: %w", err),
		}
	}

	return nil
}
