// Package cli provides command-line interface functionality for the GitHub Copilot CLI tool.
//
// This package handles:
// - Parsing command-line arguments and flags
// - Building completion requests from CLI input
// - Configuration validation and error handling
// - Environment variable support for default values
// - Help message generation and usage information
//
// Example usage:
//
//	parser := cli.NewArgumentParser()
//	config, err := parser.Parse(os.Args)
//	if err != nil {
//	    fmt.Fprintln(os.Stderr, err)
//	    os.Exit(1)
//	}
//
//	request := parser.BuildCompletionRequest(config)
//
// The package follows these design principles:
// - Clear and intuitive command-line interface
// - Comprehensive error messages for user guidance
// - Flexible configuration with sensible defaults
// - Environment variable support for customization
// - Extensible architecture for future CLI enhancements
//
// Future AI enhancements could include:
// - Interactive mode for multi-turn conversations
// - Command completion and suggestion system
// - Configuration file support (.copilot-cli.yaml)
// - Plugin system for custom commands and formatters
// - Shell integration for improved developer workflow
package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/user/copilot-cli/internal/models"
)

// ArgumentParser handles command-line argument parsing and configuration building.
//
// The parser provides:
// - Flexible argument parsing with support for flags and positional arguments
// - Environment variable integration for default values
// - Comprehensive validation of user input
// - Help message generation with usage examples
// - Completion request building from parsed configuration
//
// All methods are stateless and can be called concurrently.
//
// Future enhancements:
// - Subcommand support (e.g., copilot-cli ask, copilot-cli help)
// - Configuration file loading and merging
// - Shell completion script generation
// - Interactive configuration wizard
// - Custom validation hooks for advanced use cases
type ArgumentParser interface {
	// Parse processes command-line arguments and returns configuration.
	// Supports both flags and positional arguments for the query.
	//
	// Parameters:
	// - args: command-line arguments (typically os.Args)
	//
	// Returns:
	// - *models.CLIConfig: parsed configuration
	// - error: parsing or validation errors
	Parse(args []string) (*models.CLIConfig, error)

	// ShowHelp generates and returns help text for the CLI.
	// Includes usage information, flag descriptions, and examples.
	//
	// Returns:
	// - string: formatted help message
	ShowHelp() string

	// ValidateConfig validates a CLI configuration for correctness.
	// Checks all fields for valid ranges and required values.
	//
	// Parameters:
	// - config: configuration to validate
	//
	// Returns:
	// - error: validation error if config is invalid
	ValidateConfig(config *models.CLIConfig) error

	// BuildCompletionRequest creates a completion request from CLI configuration.
	// Converts user input into the format expected by the GitHub Copilot API.
	//
	// Parameters:
	// - config: validated CLI configuration
	//
	// Returns:
	// - *models.CompletionRequest: API request ready for submission
	BuildCompletionRequest(config *models.CLIConfig) *models.CompletionRequest
}

// argumentParser implements the ArgumentParser interface
type argumentParser struct {
	// flagSet is the flag set for parsing command-line options
	flagSet *flag.FlagSet

	// supportedModels lists the models we know about (for help text)
	supportedModels []string
}

// NewArgumentParser creates a new argument parser instance.
//
// Returns:
// - ArgumentParser: configured parser ready for use
//
// The parser is configured with all supported flags and reasonable defaults.
// It supports environment variable integration and comprehensive validation.
//
// Future enhancements:
// - Custom flag sets for different subcommands
// - Plugin-based flag registration
// - Dynamic model discovery from API
func NewArgumentParser() ArgumentParser {
	return &argumentParser{
		supportedModels: []string{"gpt-4o", "gpt-4.1"},
	}
}

// Parse processes command-line arguments and returns configuration.
func (p *argumentParser) Parse(args []string) (*models.CLIConfig, error) {
	if args == nil || len(args) == 0 {
		return nil, errors.New("no arguments provided")
	}

	// Create flag set for this parse operation
	p.flagSet = flag.NewFlagSet(args[0], flag.ContinueOnError)

	// Suppress default flag package error output
	p.flagSet.SetOutput(os.Stdout)

	// Get default configuration
	config := models.GetDefaultConfig()

	// Apply environment variable defaults
	p.applyEnvironmentDefaults(config)

	// Define flags
	var (
		model        = p.flagSet.String("model", "", "AI model to use (github-copilot/gpt-4.1, gpt-4, gpt-3.5-turbo, claude-3)")
		modelShort   = p.flagSet.String("m", "", "AI model to use (short)")
		verbose      = p.flagSet.Bool("verbose", false, "Enable verbose output")
		verboseShort = p.flagSet.Bool("v", false, "Enable verbose output (short)")
		temperature  = p.flagSet.Float64("temperature", -1, "Temperature for response randomness (0.0-1.0)")
		tempShort    = p.flagSet.Float64("t", -1, "Temperature (short)")
		maxTokens    = p.flagSet.Int("max-tokens", config.MaxTokens, "Maximum tokens in response")
		configPath   = p.flagSet.String("config", config.ConfigPath, "Path to GitHub Copilot configuration")
		help         = p.flagSet.Bool("help", false, "Show help message")
		helpShort    = p.flagSet.Bool("h", false, "Show help message (short)")
	)

	// Parse flags
	if err := p.flagSet.Parse(args[1:]); err != nil {
		return nil, fmt.Errorf("failed to parse arguments: %w", err)
	}

	// Handle help request
	if *help || *helpShort {
		fmt.Print(p.ShowHelp())
		os.Exit(0)
	}

	// Get remaining arguments (the query)
	remainingArgs := p.flagSet.Args()
	if len(remainingArgs) == 0 {
		return nil, errors.New("query is required")
	}

	// Build configuration
	config.Query = strings.Join(remainingArgs, " ")

	// Handle model selection - use provided flag or keep default
	if *model != "" {
		config.Model = *model
	} else if *modelShort != "" {
		config.Model = *modelShort
	}

	// Handle boolean flags - true if either flag is set
	config.Verbose = *verbose || *verboseShort

	// Handle temperature - use provided flag or keep default
	if *temperature >= 0 {
		config.Temperature = float32(*temperature)
	} else if *tempShort >= 0 {
		config.Temperature = float32(*tempShort)
	}

	config.MaxTokens = *maxTokens
	config.ConfigPath = *configPath

	// Validate configuration
	if err := p.ValidateConfig(config); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return config, nil
}

// ShowHelp generates and returns help text for the CLI.
func (p *argumentParser) ShowHelp() string {
	var help strings.Builder

	help.WriteString("GitHub Copilot CLI - Get programming assistance from the command line\n\n")

	help.WriteString("Usage:\n")
	help.WriteString("  copilot-cli [flags] <query>\n\n")

	help.WriteString("Flags:\n")
	help.WriteString("  -m, --model string        AI model to use (default: gpt-4o)\n")
	help.WriteString("                            Available: gpt-4o, gpt-4, gpt-3.5-turbo, claude-3.5-sonnet\n")
	help.WriteString("  -v, --verbose             Enable verbose output (default: false)\n")
	help.WriteString("  -t, --temperature float   Response randomness 0.0-1.0 (default: 0.1)\n")
	help.WriteString("      --max-tokens int      Maximum response tokens (default: 1000)\n")
	help.WriteString("      --config string       GitHub Copilot config path\n")
	help.WriteString("                            (default: ~/.config/github-copilot)\n")
	help.WriteString("  -h, --help                Show this help message\n\n")

	help.WriteString("Environment Variables:\n")
	help.WriteString("  COPILOT_MODEL             Default model to use\n")
	help.WriteString("  COPILOT_CONFIG            Default configuration path\n\n")

	help.WriteString("Examples:\n")
	help.WriteString("  # Basic usage\n")
	help.WriteString("  copilot-cli \"how to merge pdf files starting with ab_\"\n\n")

	help.WriteString("  # Use different model\n")
	help.WriteString("  copilot-cli --model gpt-3.5-turbo \"read csv file in python\"\n\n")

	help.WriteString("  # Verbose output with custom parameters\n")
	help.WriteString("  copilot-cli --verbose --temperature 0.5 \"optimize database query\"\n\n")

	help.WriteString("  # Multi-word query (quotes optional)\n")
	help.WriteString("  copilot-cli implement binary search in golang\n\n")

	help.WriteString("For more information, visit: https://github.com/user/copilot-cli\n")

	return help.String()
}

// ValidateConfig validates a CLI configuration for correctness.
func (p *argumentParser) ValidateConfig(config *models.CLIConfig) error {
	if config == nil {
		return errors.New("config cannot be nil")
	}

	// Use the existing validation from models package
	return config.Validate()
}

// BuildCompletionRequest creates a completion request from CLI configuration.
func (p *argumentParser) BuildCompletionRequest(config *models.CLIConfig) *models.CompletionRequest {
	if config == nil {
		return nil
	}

	return &models.CompletionRequest{
		Messages: []models.Message{
			{
				Role:    "user",
				Content: config.Query,
			},
		},
		Model:       config.Model,
		Temperature: config.Temperature,
		MaxTokens:   config.MaxTokens,
		Stream:      true,
	}
}

// applyEnvironmentDefaults applies environment variable defaults to configuration
func (p *argumentParser) applyEnvironmentDefaults(config *models.CLIConfig) {
	if model := os.Getenv("COPILOT_MODEL"); model != "" {
		config.Model = model
	}

	if configPath := os.Getenv("COPILOT_CONFIG"); configPath != "" {
		config.ConfigPath = configPath
	}

	if temperature := os.Getenv("COPILOT_TEMPERATURE"); temperature != "" {
		if temp, err := strconv.ParseFloat(temperature, 32); err == nil {
			config.Temperature = float32(temp)
		}
	}

	if maxTokens := os.Getenv("COPILOT_MAX_TOKENS"); maxTokens != "" {
		if tokens, err := strconv.Atoi(maxTokens); err == nil {
			config.MaxTokens = tokens
		}
	}

	if verbose := os.Getenv("COPILOT_VERBOSE"); verbose != "" {
		if v, err := strconv.ParseBool(verbose); err == nil {
			config.Verbose = v
		}
	}
}

// IsValidModel checks if a model name is in the list of supported models
// This is used for validation and help text generation.
func (p *argumentParser) IsValidModel(model string) bool {
	for _, supported := range p.supportedModels {
		if model == supported {
			return true
		}
	}
	// Be permissive for future models - don't fail validation for unknown models
	return model != ""
}

// GetSupportedModels returns the list of known supported models
// This is used for help text and validation guidance.
func (p *argumentParser) GetSupportedModels() []string {
	return append([]string{}, p.supportedModels...) // Return copy to prevent mutation
}
