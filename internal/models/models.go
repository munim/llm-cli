// Package models defines the core data structures and types used throughout the
// GitHub Copilot CLI application.
//
// This package contains:
// - Configuration structures for parsing GitHub Copilot settings
// - API request and response models for GitHub Copilot integration
// - CLI configuration and option structures
// - Error types for different failure scenarios
//
// The models are designed to be:
// - Easily serializable/deserializable for API communication
// - Testable with clear validation rules
// - Extensible for future AI model integrations
// - Thread-safe for concurrent usage
//
// Future AI enhancements could include:
// - Dynamic model selection based on query type
// - Caching strategies for frequently used configurations
// - Enhanced error categorization for better user experience
// - Support for multiple authentication providers
package models

import (
	"errors"
	"time"
)

// Common error types used throughout the application
var (
	// ErrConfigNotFound indicates the GitHub Copilot configuration file is missing
	ErrConfigNotFound = errors.New("github copilot configuration not found")

	// ErrInvalidCredentials indicates OAuth credentials are invalid or expired
	ErrInvalidCredentials = errors.New("invalid or expired credentials")

	// ErrNetworkFailure indicates network connectivity issues
	ErrNetworkFailure = errors.New("network request failed")

	// ErrInvalidAPIResponse indicates malformed API response
	ErrInvalidAPIResponse = errors.New("invalid API response format")

	// ErrRateLimitExceeded indicates API rate limits have been exceeded
	ErrRateLimitExceeded = errors.New("API rate limit exceeded")

	// ErrEmptyQuery indicates user provided empty or invalid query
	ErrEmptyQuery = errors.New("query cannot be empty")
)

// GitHubAppsConfig represents the structure of ~/.config/github-copilot/apps.json
// This file contains OAuth application credentials for GitHub Copilot authentication.
//
// Example JSON structure:
//
//	{
//	  "github.com:Iv23ctxxxxxxxxr5mv": {
//	    "oauth_token": "ghu_xxxxxxx",
//	    "user": "abdul-mux_XXXXXX",
//	    "githubAppId": "Iv23ctxxxxxxxxr5mv"
//	  }
//	}
//
// Future enhancements:
// - Support for multiple GitHub instances (enterprise)
// - Token encryption for enhanced security
// - Automatic token refresh capabilities
type GitHubAppsConfig map[string]GitHubOAuthConfig

// GitHubOAuthConfig contains OAuth credentials for GitHub authentication
type GitHubOAuthConfig struct {
	// OAuthToken is the OAuth access token for GitHub API authentication
	OAuthToken string `json:"oauth_token"`

	// User is the GitHub username (string format in actual config)
	User string `json:"user"`

	// GitHubAppID is the GitHub App identifier
	GitHubAppID string `json:"githubAppId"`
}

// GetGitHubConfig extracts the GitHub.com OAuth configuration from the apps config.
// It looks for keys that start with "github.com:" and returns the first match.
func (c GitHubAppsConfig) GetGitHubConfig() (*GitHubOAuthConfig, bool) {
	for key, config := range c {
		if key == "github.com" || (len(key) > 10 && key[:10] == "github.com") {
			return &config, true
		}
	}
	return nil, false
}

// TokenResponse represents the response from GitHub Copilot token endpoint
// This structure matches the API response from:
// https://api.github.com/copilot_internal/v2/token
//
// The response contains:
// - AccessToken: Short-lived JWT token for Copilot API access
// - ExpiresAt: Token expiration timestamp
// - RefreshToken: Token for refreshing expired access tokens
//
// Future enhancements:
// - Token caching with automatic refresh
// - Support for different token scopes
// - Enhanced error handling for token failures
type TokenResponse struct {
	// Token is the JWT access token for Copilot API requests
	Token string `json:"token"`

	// ExpiresAt indicates when the token expires (Unix timestamp)
	ExpiresAt int64 `json:"expires_at"`

	// RefreshIn indicates when to refresh the token (seconds)
	RefreshIn int64 `json:"refresh_in,omitempty"`

	// Endpoints contains the API endpoint URLs
	Endpoints struct {
		API           string `json:"api"`
		OriginTracker string `json:"origin-tracker"`
		Proxy         string `json:"proxy"`
		Telemetry     string `json:"telemetry"`
	} `json:"endpoints"`

	// Feature flags and capabilities
	AnnotationsEnabled          bool   `json:"annotations_enabled,omitempty"`
	BlackbirdClientsideIndexing bool   `json:"blackbird_clientside_indexing,omitempty"`
	ChatEnabled                 bool   `json:"chat_enabled,omitempty"`
	ChatJetbrainsEnabled        bool   `json:"chat_jetbrains_enabled,omitempty"`
	CodeQuoteEnabled            bool   `json:"code_quote_enabled,omitempty"`
	CodeReviewEnabled           bool   `json:"code_review_enabled,omitempty"`
	Codesearch                  bool   `json:"codesearch,omitempty"`
	CopilotignoreEnabled        bool   `json:"copilotignore_enabled,omitempty"`
	Prompt8K                    bool   `json:"prompt_8k,omitempty"`
	PublicSuggestions           string `json:"public_suggestions,omitempty"`
	SnippyLoadTestEnabled       bool   `json:"snippy_load_test_enabled,omitempty"`
	VscElectronFetcherV2        bool   `json:"vsc_electron_fetcher_v2,omitempty"`
	Xcode                       bool   `json:"xcode,omitempty"`
	XcodeChat                   bool   `json:"xcode_chat,omitempty"`

	// Account and quota information
	Individual           bool    `json:"individual,omitempty"`
	EnterpriseList       []int   `json:"enterprise_list,omitempty"`
	LimitedUserQuotas    *string `json:"limited_user_quotas,omitempty"`
	LimitedUserResetDate *string `json:"limited_user_reset_date,omitempty"`
	SKU                  string  `json:"sku,omitempty"`
	Telemetry            string  `json:"telemetry,omitempty"`
	TrackingId           string  `json:"tracking_id,omitempty"`

	// RefreshToken for obtaining new access tokens (if provided)
	RefreshToken string `json:"refresh_token,omitempty"`
}

// IsExpired checks if the token has expired
// Returns true if the token expiration time is in the past
func (tr *TokenResponse) IsExpired() bool {
	return time.Now().Unix() >= tr.ExpiresAt
}

// CompletionRequest represents a request to the GitHub Copilot completion API
// This structure is sent to the Copilot API to request programming assistance.
//
// The request includes:
// - Messages: Conversation context with user query
// - Model: AI model to use for completion (e.g., "gpt-4", "gpt-3.5-turbo")
// - Temperature: Controls randomness in responses (0.0 to 1.0)
// - MaxTokens: Maximum number of tokens in response
//
// Future enhancements:
// - Support for code context injection
// - File type detection for better completions
// - Conversation history for multi-turn interactions
// - Custom system prompts for specialized domains
type CompletionRequest struct {
	// Messages contains the conversation context
	Messages []Message `json:"messages"`

	// Model specifies which AI model to use (default: "github-copilot/gpt-4.1")
	Model string `json:"model"`

	// Temperature controls response randomness (0.0-1.0, default: 0.1)
	Temperature float32 `json:"temperature,omitempty"`

	// MaxTokens limits response length (default: 1000)
	MaxTokens int `json:"max_tokens,omitempty"`

	// Stream indicates whether to stream the response (default: false)
	Stream bool `json:"stream,omitempty"`
}

// Message represents a single message in the conversation context
type Message struct {
	// Role specifies the message sender ("user", "assistant", "system")
	Role string `json:"role"`

	// Content is the message text
	Content string `json:"content"`
}

// CompletionResponse represents the response from GitHub Copilot completion API
// This structure matches the API response format and includes:
// - Choices: Array of completion options (usually contains one choice)
// - Usage: Token usage statistics
// - Model: The model used for completion
//
// Future enhancements:
// - Support for multiple completion choices
// - Enhanced error handling with specific error codes
// - Response caching for identical queries
// - Metrics collection for usage analytics
type CompletionResponse struct {
	// Choices contains the completion results
	Choices []CompletionChoice `json:"choices"`

	// Usage contains token consumption statistics
	Usage CompletionUsage `json:"usage,omitempty"`

	// Model is the model used for this completion
	Model string `json:"model,omitempty"`

	// Error contains error information if the request failed
	Error *APIError `json:"error,omitempty"`
}

// CompletionChoice represents a single completion option
type CompletionChoice struct {
	// Message contains the AI-generated response
	Message Message `json:"message"`

	// Index is the choice index (usually 0 for single completions)
	Index int `json:"index"`

	// FinishReason indicates why the completion ended
	FinishReason string `json:"finish_reason,omitempty"`
}

// CompletionUsage contains token usage statistics
type CompletionUsage struct {
	// PromptTokens is the number of tokens in the input prompt
	PromptTokens int `json:"prompt_tokens"`

	// CompletionTokens is the number of tokens in the generated completion
	CompletionTokens int `json:"completion_tokens"`

	// TotalTokens is the sum of prompt and completion tokens
	TotalTokens int `json:"total_tokens"`
}

// APIError represents API error responses
type APIError struct {
	// Code is the error code (e.g., "invalid_request", "rate_limit_exceeded")
	Code string `json:"code"`

	// Message is the human-readable error message
	Message string `json:"message"`

	// Type categorizes the error (e.g., "authentication_error", "api_error")
	Type string `json:"type,omitempty"`
}

// Error implements the error interface for APIError
func (e *APIError) Error() string {
	return e.Message
}

// CLIConfig represents command-line interface configuration
// This structure holds all CLI options and settings parsed from command-line arguments.
//
// The configuration includes:
// - Query: The programming question or request from user
// - Model: AI model selection (default: "github-copilot/gpt-4.1")
// - Verbose: Enable detailed output mode
// - ConfigPath: Custom path to GitHub Copilot configuration
//
// Future enhancements:
// - Configuration file support (.copilot-cli.yaml)
// - Environment variable override support
// - Profile-based configurations for different use cases
// - Plugin system for custom formatters
type CLIConfig struct {
	// Query is the programming question or request
	Query string

	// Model specifies which AI model to use
	Model string

	// Verbose enables detailed output mode
	Verbose bool

	// ConfigPath is the path to GitHub Copilot configuration directory
	ConfigPath string

	// Temperature controls response randomness
	Temperature float32

	// MaxTokens limits response length
	MaxTokens int
}

// Validate checks if the CLI configuration is valid
// Returns an error if any required fields are missing or invalid
func (c *CLIConfig) Validate() error {
	if c.Query == "" {
		return ErrEmptyQuery
	}

	if c.Model == "" {
		return errors.New("model cannot be empty")
	}

	if c.Temperature < 0.0 || c.Temperature > 1.0 {
		return errors.New("temperature must be between 0.0 and 1.0")
	}

	if c.MaxTokens < 1 {
		return errors.New("max_tokens must be positive")
	}

	return nil
}

// GetDefaultConfig returns a CLIConfig with sensible defaults
// This function provides default values for all CLI options.
//
// Default values:
// - Model: "github-copilot/gpt-4.1" (balanced performance and quality)
// - Temperature: 0.1 (deterministic responses)
// - MaxTokens: 1000 (reasonable response length)
// - ConfigPath: "~/.config/github-copilot" (standard location)
//
// Future enhancements:
// - Environment-based defaults (e.g., COPILOT_MODEL)
// - User preference persistence
// - Context-aware model selection
func GetDefaultConfig() *CLIConfig {
	return &CLIConfig{
		Model:       "gpt-4o",
		Temperature: 0.1,
		MaxTokens:   1000,
		ConfigPath:  "~/.config/github-copilot",
		Verbose:     false,
	}
}
