// Package client provides HTTP client functionality for GitHub Copilot API integration.
//
// This package handles:
// - Authentication with GitHub Copilot token endpoint
// - Making completion requests to GitHub Copilot API
// - HTTP request/response processing with proper error handling
// - Retry logic for transient failures
// - Request timeout and cancellation support
//
// Example usage:
//
//	client := client.NewGitHubClient(&http.Client{Timeout: 30 * time.Second})
//	token, err := client.GetToken("gho_oauth_token")
//	if err != nil {
//	    return fmt.Errorf("failed to get token: %w", err)
//	}
//
//	request := &models.CompletionRequest{
//	    Messages: []models.Message{{Role: "user", Content: "How to sort array?"}},
//	    Model: "gpt-4",
//	}
//	response, err := client.GetCompletion(token.Token, request)
//
// The package follows these design principles:
// - Robust error handling with appropriate error types
// - Configurable retry logic for transient failures
// - Thread-safe concurrent request support
// - Context-aware request cancellation
// - Comprehensive request/response logging capabilities
//
// Future AI enhancements could include:
// - Automatic model selection based on query complexity
// - Response caching for identical queries
// - Request batching for improved throughput
// - Enhanced telemetry and metrics collection
// - Circuit breaker pattern for API reliability
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/user/copilot-cli/internal/models"
)

const (
	// DefaultBaseURL is the base URL for GitHub API
	DefaultBaseURL = "https://api.github.com"

	// CopilotBaseURL is the base URL for GitHub Copilot completions
	CopilotBaseURL = "https://api.business.githubcopilot.com"

	// TokenEndpoint is the path for token requests
	TokenEndpoint = "/copilot_internal/v2/token"

	// CompletionEndpoint is the path for completion requests
	CompletionEndpoint = "/chat/completions"

	// UserAgent is the user agent string for requests
	UserAgent = "copilot-cli/1.0"

	// IntegrationID is the Copilot integration identifier
	IntegrationID = "vscode-chat"

	// DefaultTimeout is the default request timeout
	DefaultTimeout = 30 * time.Second

	// DefaultRetries is the default number of retry attempts
	DefaultRetries = 3

	// DefaultRetryDelay is the default delay between retry attempts
	DefaultRetryDelay = 1 * time.Second
)

// GitHubClient handles HTTP communication with GitHub Copilot APIs.
//
// The client provides:
// - Token retrieval from GitHub Copilot token endpoint
// - Completion requests to GitHub Copilot completion API
// - Automatic retry logic with exponential backoff
// - Configurable timeouts and request headers
// - Thread-safe concurrent request handling
//
// All methods are thread-safe and can be called concurrently.
//
// Future enhancements:
// - Request/response middleware support
// - Automatic rate limit handling
// - Connection pooling optimization
// - Circuit breaker implementation
// - Enhanced metrics and observability
type GitHubClient interface {
	// GetToken exchanges an OAuth token for a GitHub Copilot access token.
	// This method calls the GitHub Copilot internal token endpoint.
	//
	// Parameters:
	// - oauthToken: GitHub OAuth token from apps.json
	//
	// Returns:
	// - *models.TokenResponse: token data with expiration
	// - error: authentication or network errors
	GetToken(oauthToken string) (*models.TokenResponse, error)

	// GetTokenWithContext exchanges an OAuth token with context support.
	// Allows request cancellation and timeout control.
	//
	// Parameters:
	// - ctx: context for cancellation and timeout
	// - oauthToken: GitHub OAuth token from apps.json
	//
	// Returns:
	// - *models.TokenResponse: token data with expiration
	// - error: authentication, network, or context errors
	GetTokenWithContext(ctx context.Context, oauthToken string) (*models.TokenResponse, error)

	// GetCompletion sends a completion request to GitHub Copilot API.
	// This method handles the main AI completion functionality.
	//
	// Parameters:
	// - tokenResponse: Full token response containing endpoints and access token
	// - request: completion request with messages and model
	//
	// Returns:
	// - *models.CompletionResponse: AI completion response
	// - error: API or network errors
	GetCompletion(tokenResponse *models.TokenResponse, request *models.CompletionRequest) (*models.CompletionResponse, error)

	// GetCompletionWithContext sends completion request with context support.
	// Allows request cancellation and timeout control.
	//
	// Parameters:
	// - ctx: context for cancellation and timeout
	// - tokenResponse: Full token response containing endpoints and access token
	// - request: completion request with messages and model
	//
	// Returns:
	// - *models.CompletionResponse: AI completion response
	// - error: API, network, or context errors
	GetCompletionWithContext(ctx context.Context, tokenResponse *models.TokenResponse, request *models.CompletionRequest) (*models.CompletionResponse, error)

	// SetBaseURL overrides the default GitHub API base URL.
	// This method is primarily used for testing with mock servers.
	//
	// Parameters:
	// - baseURL: new base URL for GitHub API requests
	SetBaseURL(baseURL string)

	// SetRetryConfig configures retry behavior for failed requests.
	//
	// Parameters:
	// - maxRetries: maximum number of retry attempts
	// - retryDelay: base delay between retry attempts
	SetRetryConfig(maxRetries int, retryDelay time.Duration)
}

// githubClient implements the GitHubClient interface
type githubClient struct {
	// httpClient is the underlying HTTP client
	httpClient *http.Client

	// baseURL is the base URL for GitHub API requests
	baseURL string

	// copilotBaseURL is the base URL for Copilot completion requests
	copilotBaseURL string

	// maxRetries is the maximum number of retry attempts
	maxRetries int

	// retryDelay is the base delay between retry attempts
	retryDelay time.Duration

	// userAgent is the user agent string for requests
	userAgent string

	// debug enables debug logging
	debug bool
}

// NewGitHubClient creates a new GitHub API client.
//
// Parameters:
// - httpClient: HTTP client for making requests (can be nil for default)
//
// Returns:
// - GitHubClient: configured client instance
//
// If httpClient is nil, a default client with reasonable timeout is created.
// The client is configured with:
// - Default GitHub API base URL
// - Standard retry logic (3 retries with exponential backoff)
// - Appropriate user agent and headers
//
// Future enhancements:
// - Configuration validation
// - Built-in connection pooling
// - Default middleware installation
func NewGitHubClient(httpClient *http.Client) GitHubClient {
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: DefaultTimeout,
		}
	}

	// Check for debug mode via environment variable
	debug := os.Getenv("COPILOT_DEBUG") != ""

	return &githubClient{
		httpClient:     httpClient,
		baseURL:        DefaultBaseURL,
		copilotBaseURL: CopilotBaseURL,
		maxRetries:     DefaultRetries,
		retryDelay:     DefaultRetryDelay,
		userAgent:      UserAgent,
		debug:          debug,
	}
}

// GetToken exchanges an OAuth token for a GitHub Copilot access token.
func (c *githubClient) GetToken(oauthToken string) (*models.TokenResponse, error) {
	return c.GetTokenWithContext(context.Background(), oauthToken)
}

// GetTokenWithContext exchanges an OAuth token with context support.
func (c *githubClient) GetTokenWithContext(ctx context.Context, oauthToken string) (*models.TokenResponse, error) {
	if oauthToken == "" {
		return nil, models.ErrInvalidCredentials
	}

	url := c.baseURL + TokenEndpoint
	c.debugLog("Getting token from URL: %s", url)
	c.debugLog("OAuth token: %s...%s", oauthToken[:min(10, len(oauthToken))], oauthToken[max(0, len(oauthToken)-10):])

	// Create request
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Authorization", "Bearer "+oauthToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	// Log request details
	c.debugLogRequest(req, nil)

	// Make request with retries
	var response *models.TokenResponse
	err = c.doWithRetry(ctx, req, func(resp *http.Response) error {
		return c.parseTokenResponse(resp, &response)
	})

	if err != nil {
		return nil, err
	}

	return response, nil
}

// GetCompletion sends a completion request to GitHub Copilot API.
func (c *githubClient) GetCompletion(tokenResponse *models.TokenResponse, request *models.CompletionRequest) (*models.CompletionResponse, error) {
	return c.GetCompletionWithContext(context.Background(), tokenResponse, request)
}

// GetCompletionWithContext sends completion request with context support.
func (c *githubClient) GetCompletionWithContext(ctx context.Context, tokenResponse *models.TokenResponse, request *models.CompletionRequest) (*models.CompletionResponse, error) {
	if tokenResponse == nil || tokenResponse.Token == "" {
		return nil, models.ErrInvalidCredentials
	}

	if request == nil || len(request.Messages) == 0 {
		return nil, models.ErrEmptyQuery
	}

	// Use dynamic endpoint from token response if available, otherwise fallback to static
	baseURL := c.copilotBaseURL
	if tokenResponse.Endpoints.API != "" {
		baseURL = tokenResponse.Endpoints.API
		c.debugLog("Using dynamic API endpoint from token response: %s", baseURL)
	} else {
		c.debugLog("Using static API endpoint (no dynamic endpoint in token): %s", baseURL)
	}

	url := baseURL + CompletionEndpoint
	c.debugLog("Getting completion from URL: %s", url)
	c.debugLog("Access token: %s...%s", tokenResponse.Token[:min(10, len(tokenResponse.Token))], tokenResponse.Token[max(0, len(tokenResponse.Token)-10):])
	c.debugLog("Request model: %s", request.Model)
	c.debugLog("Request messages count: %d", len(request.Messages))

	// Serialize request body
	requestBody, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create request
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(requestBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Authorization", "Bearer "+tokenResponse.Token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Copilot-Integration-Id", IntegrationID)

	// Log request details
	c.debugLogRequest(req, requestBody)

	// Make request with retries
	var response *models.CompletionResponse
	err = c.doWithRetry(ctx, req, func(resp *http.Response) error {
		return c.parseCompletionResponse(resp, &response)
	})

	if err != nil {
		return nil, err
	}

	return response, nil
}

// SetBaseURL overrides the default GitHub API base URL.
func (c *githubClient) SetBaseURL(baseURL string) {
	c.baseURL = baseURL
	c.copilotBaseURL = baseURL // For testing, use same base URL
}

// SetRetryConfig configures retry behavior for failed requests.
func (c *githubClient) SetRetryConfig(maxRetries int, retryDelay time.Duration) {
	c.maxRetries = maxRetries
	c.retryDelay = retryDelay
}

// doWithRetry executes an HTTP request with retry logic
func (c *githubClient) doWithRetry(ctx context.Context, req *http.Request, parseResponse func(*http.Response) error) error {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		// Clone request for retry attempts
		reqClone := req.Clone(ctx)

		// Execute request
		resp, err := c.httpClient.Do(reqClone)
		if err != nil {
			lastErr = fmt.Errorf("%w: %v", models.ErrNetworkFailure, err)

			// Check if this is a retryable error
			if !c.isRetryable(err) || attempt == c.maxRetries {
				break
			}

			// Wait before retry
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.calculateRetryDelay(attempt)):
				continue
			}
		}
		defer resp.Body.Close()

		// Check for HTTP errors
		if err := c.checkHTTPError(resp); err != nil {
			lastErr = err

			// Check if HTTP error is retryable
			if !c.isRetryableHTTPError(resp.StatusCode) || attempt == c.maxRetries {
				break
			}

			// Wait before retry
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.calculateRetryDelay(attempt)):
				continue
			}
		}

		// Parse response
		if err := parseResponse(resp); err != nil {
			return err
		}

		// Success
		return nil
	}

	return lastErr
}

// parseTokenResponse parses token endpoint response
func (c *githubClient) parseTokenResponse(resp *http.Response, result **models.TokenResponse) error {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%w: failed to read response body", models.ErrInvalidAPIResponse)
	}

	// Log response details
	c.debugLogResponse(resp, body)

	var token models.TokenResponse
	if err := json.Unmarshal(body, &token); err != nil {
		return fmt.Errorf("%w: invalid JSON response", models.ErrInvalidAPIResponse)
	}

	// Log parsed token info (without exposing the actual token)
	if c.debug && token.Token != "" {
		c.debugLog("Successfully parsed token response, token length: %d", len(token.Token))
	}

	*result = &token
	return nil
}

// parseCompletionResponse parses completion endpoint response (handles both JSON and streaming)
func (c *githubClient) parseCompletionResponse(resp *http.Response, result **models.CompletionResponse) error {
	// Check if this is a streaming response
	contentType := resp.Header.Get("Content-Type")
	if strings.Contains(contentType, "text/event-stream") {
		return c.parseStreamingResponse(resp, result)
	}

	// Handle regular JSON response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%w: failed to read response body", models.ErrInvalidAPIResponse)
	}

	// Log response details
	c.debugLogResponse(resp, body)

	var completion models.CompletionResponse
	if err := json.Unmarshal(body, &completion); err != nil {
		return fmt.Errorf("%w: invalid JSON response", models.ErrInvalidAPIResponse)
	}

	// Log parsed completion info
	if c.debug {
		c.debugLog("Successfully parsed completion response, choices count: %d", len(completion.Choices))
		if completion.Usage.TotalTokens > 0 {
			c.debugLog("Token usage - Prompt: %d, Completion: %d, Total: %d",
				completion.Usage.PromptTokens, completion.Usage.CompletionTokens, completion.Usage.TotalTokens)
		}
		if completion.Model != "" {
			c.debugLog("Model used: %s", completion.Model)
		}
	}

	// Check for API error in response
	if completion.Error != nil {
		c.debugLog("API error in response: %s (code: %s)", completion.Error.Message, completion.Error.Code)
		switch completion.Error.Code {
		case "authentication_failed", "invalid_token":
			return models.ErrInvalidCredentials
		case "rate_limit_exceeded":
			return models.ErrRateLimitExceeded
		default:
			return fmt.Errorf("API error: %s", completion.Error.Message)
		}
	}

	*result = &completion
	return nil
}

// parseStreamingResponse parses Server-Sent Events streaming response
func (c *githubClient) parseStreamingResponse(resp *http.Response, result **models.CompletionResponse) error {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%w: failed to read response body", models.ErrInvalidAPIResponse)
	}

	// Log response details
	c.debugLogResponse(resp, body)

	// Parse streaming response and aggregate into a single completion
	completion := &models.CompletionResponse{
		Choices: []models.CompletionChoice{{
			Index: 0,
			Message: models.Message{
				Role:    "assistant",
				Content: "",
			},
		}},
	}

	// Split by lines and process SSE events
	lines := strings.Split(string(body), "\n")
	var content strings.Builder

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		// Extract JSON from "data: " prefix
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		// Skip empty data
		if strings.TrimSpace(data) == "" {
			continue
		}

		// Parse the JSON chunk
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
					Role    string `json:"role"`
				} `json:"delta"`
				Index        int    `json:"index"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Model string `json:"model"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}

		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			c.debugLog("Failed to parse chunk: %s, error: %v", data, err)
			continue
		}

		// Aggregate content from streaming chunks
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			content.WriteString(chunk.Choices[0].Delta.Content)
		}

		// Set model if available
		if chunk.Model != "" {
			completion.Model = chunk.Model
		}

		// Set usage if available
		if chunk.Usage.TotalTokens > 0 {
			completion.Usage = models.CompletionUsage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}
		}

		// Set finish reason if available
		if len(chunk.Choices) > 0 && chunk.Choices[0].FinishReason != "" {
			completion.Choices[0].FinishReason = chunk.Choices[0].FinishReason
		}
	}

	// Set the aggregated content
	completion.Choices[0].Message.Content = content.String()

	// Log parsed streaming completion info
	if c.debug {
		c.debugLog("Successfully parsed streaming response, content length: %d", len(completion.Choices[0].Message.Content))
		if completion.Usage.TotalTokens > 0 {
			c.debugLog("Token usage - Prompt: %d, Completion: %d, Total: %d",
				completion.Usage.PromptTokens, completion.Usage.CompletionTokens, completion.Usage.TotalTokens)
		}
		if completion.Model != "" {
			c.debugLog("Model used: %s", completion.Model)
		}
	}

	*result = completion
	return nil
}

// checkHTTPError checks for HTTP-level errors
func (c *githubClient) checkHTTPError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		// Log error response for debugging
		if body, err := io.ReadAll(resp.Body); err == nil {
			c.debugLogResponse(resp, body)
			// Reset body for potential re-reading
			resp.Body = io.NopCloser(bytes.NewReader(body))
		}
		return models.ErrInvalidCredentials
	case http.StatusTooManyRequests:
		// Log error response for debugging
		if body, err := io.ReadAll(resp.Body); err == nil {
			c.debugLogResponse(resp, body)
			// Reset body for potential re-reading
			resp.Body = io.NopCloser(bytes.NewReader(body))
		}
		return models.ErrRateLimitExceeded
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		// Log error response for debugging
		if body, err := io.ReadAll(resp.Body); err == nil {
			c.debugLogResponse(resp, body)
			// Reset body for potential re-reading
			resp.Body = io.NopCloser(bytes.NewReader(body))
		}
		return models.ErrNetworkFailure
	default:
		// Try to read error message from response body
		body, _ := io.ReadAll(resp.Body)
		// Log error response for debugging
		c.debugLogResponse(resp, body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
}

// isRetryable checks if an error is retryable
func (c *githubClient) isRetryable(err error) bool {
	// Network errors are generally retryable
	return strings.Contains(err.Error(), "timeout") ||
		strings.Contains(err.Error(), "connection") ||
		strings.Contains(err.Error(), "temporary")
}

// isRetryableHTTPError checks if an HTTP status code is retryable
func (c *githubClient) isRetryableHTTPError(statusCode int) bool {
	switch statusCode {
	case http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		http.StatusTooManyRequests:
		return true
	default:
		return false
	}
}

// calculateRetryDelay calculates delay for retry attempts with exponential backoff
func (c *githubClient) calculateRetryDelay(attempt int) time.Duration {
	// Exponential backoff: baseDelay * 2^attempt
	delay := c.retryDelay
	for i := 0; i < attempt; i++ {
		delay *= 2
	}

	// Cap at maximum delay
	maxDelay := 30 * time.Second
	if delay > maxDelay {
		delay = maxDelay
	}

	return delay
}

// debugLog prints debug information if debug mode is enabled
func (c *githubClient) debugLog(format string, args ...interface{}) {
	if c.debug {
		log.Printf("[DEBUG] "+format, args...)
	}
}

// debugLogRequest logs request details
func (c *githubClient) debugLogRequest(req *http.Request, body []byte) {
	if !c.debug {
		return
	}

	log.Printf("[DEBUG] === HTTP REQUEST ===")
	log.Printf("[DEBUG] Method: %s", req.Method)
	log.Printf("[DEBUG] URL: %s", req.URL.String())
	log.Printf("[DEBUG] Headers:")
	for name, values := range req.Header {
		for _, value := range values {
			// Mask sensitive headers
			if strings.ToLower(name) == "authorization" && len(value) > 20 {
				log.Printf("[DEBUG]   %s: %s...%s", name, value[:10], value[len(value)-10:])
			} else {
				log.Printf("[DEBUG]   %s: %s", name, value)
			}
		}
	}
	if len(body) > 0 {
		log.Printf("[DEBUG] Body: %s", string(body))
	}
}

// debugLogResponse logs response details
func (c *githubClient) debugLogResponse(resp *http.Response, body []byte) {
	if !c.debug {
		return
	}

	log.Printf("[DEBUG] === HTTP RESPONSE ===")
	log.Printf("[DEBUG] Status: %d %s", resp.StatusCode, resp.Status)
	log.Printf("[DEBUG] Headers:")
	for name, values := range resp.Header {
		for _, value := range values {
			log.Printf("[DEBUG]   %s: %s", name, value)
		}
	}
	if len(body) > 0 && len(body) < 1000 { // Don't log huge responses
		log.Printf("[DEBUG] Body: %s", string(body))
	} else if len(body) >= 1000 {
		log.Printf("[DEBUG] Body: %s... (truncated, %d bytes total)", string(body[:500]), len(body))
	}
}

// min returns the smaller of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// max returns the larger of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
