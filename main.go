// GitHub Copilot CLI - A command-line interface for GitHub Copilot
//
// This application provides a streamlined way to interact with GitHub Copilot
// from the command line, allowing developers to get programming assistance
// without leaving their terminal environment.
//
// Features:
// - Direct integration with GitHub Copilot APIs
// - Syntax highlighting for code responses
// - Configurable AI models and parameters
// - Robust error handling with helpful guidance
// - Comprehensive logging and verbose output options
//
// Usage:
//
//	copilot-cli "how to merge PDF files starting with ab_"
//	copilot-cli --model gpt-3.5-turbo "read csv file in python"
//	copilot-cli --verbose --temperature 0.5 "optimize database query"
//
// The application follows a modular architecture with clear separation of concerns:
// - CLI parsing and configuration (pkg/cli)
// - Authentication and token management (pkg/auth)
// - HTTP client and API integration (pkg/client)
// - Response formatting and terminal output (pkg/formatter)
// - Core data models and validation (internal/models)
//
// Future enhancements could include:
// - Interactive mode for multi-turn conversations
// - Configuration file support for persistent settings
// - Plugin system for custom formatters and extensions
// - Shell integration and command completion
// - Offline caching of frequent queries
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/user/copilot-cli/pkg/auth"
	"github.com/user/copilot-cli/pkg/cli"
	"github.com/user/copilot-cli/pkg/client"
	"github.com/user/copilot-cli/pkg/formatter"
)

// Application represents the main application state and dependencies.
// This structure holds all the components needed for the CLI application
// to function, including parsers, clients, formatters, and configuration.
//
// The application follows dependency injection principles, making it
// easy to test and extend individual components.
type Application struct {
	// argParser handles command-line argument parsing and validation
	argParser cli.ArgumentParser

	// tokenManager handles GitHub Copilot authentication
	tokenManager auth.TokenManager

	// apiClient handles HTTP communication with GitHub APIs
	apiClient client.GitHubClient

	// formatter handles response formatting and terminal output
	formatter formatter.ResponseFormatter
}

// NewApplication creates a new application instance with default dependencies.
//
// Returns:
// - *Application: configured application ready to run
//
// The application is initialized with:
// - Command-line argument parser
// - GitHub authentication manager
// - HTTP client with reasonable defaults
// - Response formatter with terminal detection
//
// Future enhancements:
// - Configuration-based dependency injection
// - Plugin loading and initialization
// - Health check capabilities
func NewApplication() *Application {
	// Create HTTP client with appropriate timeout
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
	}

	return &Application{
		argParser:    cli.NewArgumentParser(),
		tokenManager: nil, // Will be initialized after config parsing
		apiClient:    client.NewGitHubClient(httpClient),
		formatter:    formatter.NewResponseFormatter(),
	}
}

// Run executes the main application logic with the provided command-line arguments.
//
// This method orchestrates the complete workflow:
// 1. Parse command-line arguments and validate configuration
// 2. Authenticate with GitHub Copilot using stored credentials
// 3. Build and send completion request to Copilot API
// 4. Format and display the response to the user
// 5. Handle errors gracefully with helpful messages
//
// Parameters:
// - args: command-line arguments (typically os.Args)
//
// Returns:
// - int: exit code (0 for success, non-zero for errors)
//
// Exit codes:
// - 0: Success
// - 1: Configuration or argument errors
// - 2: Authentication errors
// - 3: Network or API errors
// - 4: Unexpected errors
func (app *Application) Run(args []string) int {
	// Parse command-line arguments
	config, err := app.argParser.Parse(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, app.formatter.FormatError(err))
		return 1
	}

	// Expand config path if it contains tilde
	configPath := expandPath(config.ConfigPath)

	// Initialize token manager with config path
	app.tokenManager = auth.NewTokenManager(configPath, app.apiClient)

	// Get access token for GitHub Copilot API
	tokenResponse, err := app.tokenManager.GetTokenResponse()
	if err != nil {
		fmt.Fprintln(os.Stderr, app.formatter.FormatError(err))
		return 2
	}

	// Build completion request from CLI configuration
	request := app.argParser.BuildCompletionRequest(config)
	if request == nil {
		fmt.Fprintln(os.Stderr, app.formatter.FormatError(fmt.Errorf("failed to build completion request")))
		return 1
	}

	// Create context with reasonable timeout
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Make completion request to GitHub Copilot API
	response, err := app.apiClient.GetCompletionWithContext(ctx, tokenResponse, request)
	if err != nil {
		fmt.Fprintln(os.Stderr, app.formatter.FormatError(err))
		return 3
	}

	// Format and display the response
	formattedResponse := app.formatter.Format(response, config.Verbose)
	fmt.Print(formattedResponse)

	return 0
}

// main is the application entry point.
//
// This function:
// 1. Creates a new application instance
// 2. Executes the main application logic
// 3. Exits with the appropriate exit code
//
// The main function is kept minimal to facilitate testing and
// allow for alternative entry points if needed.
func main() {
	app := NewApplication()
	exitCode := app.Run(os.Args)
	os.Exit(exitCode)
}

// Helper functions

// expandPath expands a file path that may contain ~ (tilde) to represent
// the user's home directory. This is a common convention in Unix-like systems.
//
// Parameters:
// - path: file path that may contain ~
//
// Returns:
// - string: expanded file path with ~ replaced by home directory
//
// If the path doesn't start with ~, it's returned unchanged.
// If the home directory cannot be determined, the original path is returned.
func expandPath(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}

	// Get user home directory
	homeDir, err := os.UserHomeDir()
	if err != nil {
		// If we can't get home directory, return original path
		return path
	}

	// Replace ~ with home directory
	if path == "~" {
		return homeDir
	}

	if strings.HasPrefix(path, "~/") {
		return filepath.Join(homeDir, path[2:])
	}

	// Return original if ~ is not at the beginning or followed by /
	return path
}
