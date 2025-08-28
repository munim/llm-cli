// Package auth provides GitHub Copilot authentication and token management.
//
// This package handles:
// - Reading OAuth credentials from GitHub Copilot configuration files
// - Authenticating with GitHub's Copilot internal APIs
// - Token caching and refresh logic
// - Error handling for authentication failures
//
// Example usage:
//
//	manager := auth.NewTokenManager("~/.config/github-copilot", httpClient)
//	token, err := manager.GetAccessToken()
//	if err != nil {
//	    return fmt.Errorf("authentication failed: %w", err)
//	}
//
// The package follows these design principles:
// - Fails fast with descriptive errors
// - Caches tokens to minimize API calls
// - Automatically refreshes expired tokens
// - Thread-safe for concurrent usage
//
// Future AI enhancements could include:
// - Automatic retry logic with exponential backoff
// - Multiple authentication provider support (GitHub Enterprise)
// - Token encryption for enhanced security
// - Biometric authentication integration
// - SSO integration for enterprise environments
package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/user/copilot-cli/internal/models"
)

// TokenManager handles GitHub Copilot authentication workflows.
//
// The TokenManager follows these principles:
// - Fails fast with descriptive errors
// - Caches tokens to minimize API calls
// - Automatically refreshes expired tokens
// - Thread-safe for concurrent usage
//
// Future AI enhancements could include:
// - Automatic retry logic with exponential backoff
// - Multiple authentication provider support
// - Token encryption for enhanced security
type TokenManager interface {
	// GetAccessToken retrieves a valid GitHub Copilot access token.
	// Returns cached token if available and valid, otherwise fetches new token.
	//
	// Errors returned:
	// - ErrConfigNotFound: when apps.json is missing
	// - ErrInvalidCredentials: when OAuth credentials are invalid
	// - ErrNetworkFailure: when GitHub API is unreachable
	GetAccessToken() (string, error)

	// GetTokenResponse retrieves a full GitHub Copilot token response.
	// Returns cached token response if available and valid, otherwise fetches new token.
	// This includes endpoints and other metadata needed for API calls.
	//
	// Errors returned:
	// - ErrConfigNotFound: when apps.json is missing
	// - ErrInvalidCredentials: when OAuth credentials are invalid
	// - ErrNetworkFailure: when GitHub API is unreachable
	GetTokenResponse() (*models.TokenResponse, error)

	// LoadConfig reads and parses the GitHub Copilot configuration file.
	// This method is exposed for testing and advanced use cases.
	//
	// Returns:
	// - *models.GitHubAppsConfig: parsed configuration
	// - error: configuration loading or parsing errors
	LoadConfig() (*models.GitHubAppsConfig, error)

	// ClearCache clears the cached token and configuration.
	// This method is useful for testing or when you need to force
	// a fresh authentication flow.
	//
	// After calling this method, the next call to GetAccessToken()
	// will reload the configuration and fetch a new token from the API.
	//
	// This method is thread-safe and can be called concurrently.
	ClearCache()
}

// HTTPClient defines the interface for making HTTP requests to GitHub APIs.
// This interface allows for easy mocking in tests and supports different
// HTTP client implementations (standard library, custom clients, etc.).
//
// Future enhancements:
// - Support for HTTP/2 and connection pooling
// - Built-in retry logic with exponential backoff
// - Request/response middleware support
// - Metrics collection for API usage
type HTTPClient interface {
	// GetToken exchanges an OAuth token for a GitHub Copilot access token.
	// This method calls the GitHub Copilot token endpoint and returns
	// a structured response containing the JWT access token.
	//
	// Parameters:
	// - oauthToken: GitHub OAuth token from apps.json
	//
	// Returns:
	// - *models.TokenResponse: token data with expiration
	// - error: network or authentication errors
	GetToken(oauthToken string) (*models.TokenResponse, error)
}

// tokenManager implements the TokenManager interface
// This is the main implementation that handles all authentication logic.
type tokenManager struct {
	// configDir is the path to GitHub Copilot configuration directory
	configDir string

	// httpClient handles API communication with GitHub
	httpClient HTTPClient

	// cachedToken stores the last retrieved valid token
	cachedToken *models.TokenResponse

	// mutex protects concurrent access to cachedToken
	mutex sync.RWMutex

	// config caches the loaded configuration
	config *models.GitHubAppsConfig

	// configMutex protects concurrent access to config
	configMutex sync.RWMutex

	// cacheDir is the path to token cache directory (~/.cache/llm-cli/)
	cacheDir string
}

// NewTokenManager creates a new TokenManager instance.
//
// Parameters:
// - configDir: path to GitHub Copilot configuration directory
// - httpClient: HTTP client for making API requests
//
// Returns:
// - TokenManager: configured token manager instance
//
// The manager is thread-safe and can be used concurrently across
// multiple goroutines. It automatically handles token caching and
// refresh logic to minimize API calls.
//
// Future enhancements:
// - Configuration validation on creation
// - Health check capabilities
// - Metrics collection setup
func NewTokenManager(configDir string, httpClient HTTPClient) TokenManager {
	// Get home directory for cache path
	homeDir, err := os.UserHomeDir()
	if err != nil {
		// Fallback to /tmp if home directory is not available
		homeDir = "/tmp"
	}
	cacheDir := filepath.Join(homeDir, ".cache", "llm-cli")

	return &tokenManager{
		configDir:  configDir,
		httpClient: httpClient,
		cacheDir:   cacheDir,
	}
}

// NewTokenManagerWithCacheDir creates a new TokenManager instance with a custom cache directory.
// This is primarily used for testing to avoid cache conflicts.
func NewTokenManagerWithCacheDir(configDir, cacheDir string, httpClient HTTPClient) TokenManager {
	return &tokenManager{
		configDir:  configDir,
		httpClient: httpClient,
		cacheDir:   cacheDir,
	}
}

// GetAccessToken retrieves a valid GitHub Copilot access token.
//
// This method implements the following logic:
// 1. Check if we have a cached valid token in memory
// 2. If not, check if we have a cached valid token on disk
// 3. If not, load OAuth credentials from config
// 4. Exchange OAuth token for Copilot access token
// 5. Cache the new token both in memory and on disk for future use
// 6. Return the access token
//
// The method is thread-safe and handles concurrent access properly.
// Multiple goroutines can call this method simultaneously without
// causing race conditions or duplicate API calls.
//
// Error handling:
// - Returns models.ErrConfigNotFound if apps.json is missing
// - Returns models.ErrInvalidCredentials for auth failures
// - Returns models.ErrNetworkFailure for network issues
// - Wraps other errors with appropriate context
func (tm *tokenManager) GetAccessToken() (string, error) {
	// Check for cached valid token first (read lock)
	tm.mutex.RLock()
	if tm.cachedToken != nil && !tm.cachedToken.IsExpired() {
		token := tm.cachedToken.Token
		tm.mutex.RUnlock()
		return token, nil
	}
	tm.mutex.RUnlock()

	// Need to get new token (write lock)
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	// Double-check pattern: another goroutine might have updated token
	if tm.cachedToken != nil && !tm.cachedToken.IsExpired() {
		return tm.cachedToken.Token, nil
	}

	// Check disk cache for valid token
	diskToken, err := tm.loadTokenFromDisk()
	if err != nil {
		// Log error but continue to fetch new token
		// Disk cache errors shouldn't prevent authentication
	}
	if diskToken != nil && !diskToken.IsExpired() {
		// Found valid token on disk, cache it in memory
		tm.cachedToken = diskToken
		return diskToken.Token, nil
	}

	// Load configuration if not already loaded
	config, err := tm.loadConfigInternal()
	if err != nil {
		return "", fmt.Errorf("failed to load config: %w", err)
	}

	// Get GitHub config from loaded configuration
	githubConfig, found := config.GetGitHubConfig()
	if !found {
		return "", fmt.Errorf("%w: no GitHub configuration found", models.ErrInvalidCredentials)
	}

	// Validate OAuth token
	if githubConfig.OAuthToken == "" {
		return "", models.ErrInvalidCredentials
	}

	// Get new access token from GitHub API
	tokenResponse, err := tm.httpClient.GetToken(githubConfig.OAuthToken)
	if err != nil {
		return "", fmt.Errorf("failed to get access token: %w", err)
	}

	// Cache the new token in memory
	tm.cachedToken = tokenResponse

	// Save token to disk cache (don't fail if this fails)
	if saveErr := tm.saveTokenToDisk(tokenResponse); saveErr != nil {
		// Log error but don't fail the authentication
		// Disk cache is an optimization, not a requirement
	}

	return tokenResponse.Token, nil
}

// GetTokenResponse retrieves a full GitHub Copilot token response.
func (tm *tokenManager) GetTokenResponse() (*models.TokenResponse, error) {
	// Check for cached valid token first (read lock)
	tm.mutex.RLock()
	if tm.cachedToken != nil && !tm.cachedToken.IsExpired() {
		tokenResponse := tm.cachedToken
		tm.mutex.RUnlock()
		return tokenResponse, nil
	}
	tm.mutex.RUnlock()

	// Need to get new token (write lock)
	tm.mutex.Lock()
	defer tm.mutex.Unlock()

	// Double-check pattern: another goroutine might have updated token
	if tm.cachedToken != nil && !tm.cachedToken.IsExpired() {
		return tm.cachedToken, nil
	}

	// Check disk cache for valid token
	diskToken, err := tm.loadTokenFromDisk()
	if err != nil {
		// Log error but continue to fetch new token
		// Disk cache errors shouldn't prevent authentication
	}
	if diskToken != nil && !diskToken.IsExpired() {
		// Found valid token on disk, cache it in memory
		tm.cachedToken = diskToken
		return diskToken, nil
	}

	// Load configuration if not already loaded
	config, err := tm.loadConfigInternal()
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// Get GitHub config from loaded configuration
	githubConfig, found := config.GetGitHubConfig()
	if !found {
		return nil, fmt.Errorf("%w: no GitHub configuration found", models.ErrInvalidCredentials)
	}

	// Validate OAuth token
	if githubConfig.OAuthToken == "" {
		return nil, models.ErrInvalidCredentials
	}

	// Get new access token from GitHub API
	tokenResponse, err := tm.httpClient.GetToken(githubConfig.OAuthToken)
	if err != nil {
		return nil, fmt.Errorf("failed to get access token: %w", err)
	}

	// Cache the new token in memory
	tm.cachedToken = tokenResponse

	// Save token to disk cache (don't fail if this fails)
	if saveErr := tm.saveTokenToDisk(tokenResponse); saveErr != nil {
		// Log error but don't fail the authentication
		// Disk cache is an optimization, not a requirement
	}

	return tokenResponse, nil
}

// LoadConfig reads and parses the GitHub Copilot configuration file.
//
// This method loads the apps.json file from the configured directory
// and parses it into a structured configuration object. The configuration
// is cached after the first successful load.
//
// File location: {configDir}/apps.json
// Expected format: GitHub Copilot apps.json structure
//
// Error handling:
// - Returns models.ErrConfigNotFound if file doesn't exist
// - Returns models.ErrInvalidCredentials for parsing errors
// - Returns wrapped errors for file system issues
func (tm *tokenManager) LoadConfig() (*models.GitHubAppsConfig, error) {
	tm.configMutex.RLock()
	if tm.config != nil {
		config := tm.config
		tm.configMutex.RUnlock()
		return config, nil
	}
	tm.configMutex.RUnlock()

	return tm.loadConfigInternal()
}

// loadConfigInternal handles the actual config loading with proper locking
func (tm *tokenManager) loadConfigInternal() (*models.GitHubAppsConfig, error) {
	tm.configMutex.Lock()
	defer tm.configMutex.Unlock()

	// Double-check pattern
	if tm.config != nil {
		return tm.config, nil
	}

	// Construct path to apps.json
	configPath := filepath.Join(tm.configDir, "apps.json")

	// Check if file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return nil, models.ErrConfigNotFound
	}

	// Read configuration file
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Parse JSON configuration
	var config models.GitHubAppsConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON format", models.ErrInvalidCredentials)
	}

	// Validate required fields - get GitHub config from map
	githubConfig, found := config.GetGitHubConfig()
	if !found {
		return nil, fmt.Errorf("%w: no GitHub configuration found", models.ErrInvalidCredentials)
	}

	if githubConfig.OAuthToken == "" {
		return nil, fmt.Errorf("%w: missing oauth_token", models.ErrInvalidCredentials)
	}

	// Cache the loaded config
	tm.config = &config

	return &config, nil
}

// getCacheFilePath returns the full path to the token cache file
func (tm *tokenManager) getCacheFilePath() string {
	return filepath.Join(tm.cacheDir, "token.json")
}

// ensureCacheDir creates the cache directory if it doesn't exist
func (tm *tokenManager) ensureCacheDir() error {
	return os.MkdirAll(tm.cacheDir, 0700) // rwx for owner only
}

// loadTokenFromDisk loads token from ~/.cache/llm-cli/token.json
func (tm *tokenManager) loadTokenFromDisk() (*models.TokenResponse, error) {
	cachePath := tm.getCacheFilePath()

	// Check if file exists
	if _, err := os.Stat(cachePath); os.IsNotExist(err) {
		return nil, nil // No cache file, not an error
	}

	// Read cache file
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read token cache: %w", err)
	}

	// Parse JSON
	var tokenResponse models.TokenResponse
	if err := json.Unmarshal(data, &tokenResponse); err != nil {
		// Cache file corrupted, delete it and return nil
		os.Remove(cachePath)
		return nil, fmt.Errorf("corrupted token cache, removed: %w", err)
	}

	// Check if token is expired
	if tokenResponse.IsExpired() {
		// Remove expired cache file
		os.Remove(cachePath)
		return nil, nil
	}

	return &tokenResponse, nil
}

// saveTokenToDisk saves token to ~/.cache/llm-cli/token.json
func (tm *tokenManager) saveTokenToDisk(token *models.TokenResponse) error {
	// Ensure cache directory exists
	if err := tm.ensureCacheDir(); err != nil {
		return fmt.Errorf("failed to create cache directory: %w", err)
	}

	// Marshal token to JSON
	data, err := json.MarshalIndent(token, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal token: %w", err)
	}

	// Write to cache file with secure permissions
	cachePath := tm.getCacheFilePath()
	if err := os.WriteFile(cachePath, data, 0600); err != nil {
		return fmt.Errorf("failed to write token cache: %w", err)
	}

	return nil
}

// ClearCache clears the cached token and config.
// This method is useful for testing or when you need to force
// a fresh authentication flow.
//
// After calling this method, the next call to GetAccessToken()
// will reload the configuration and fetch a new token from the API.
//
// This method is thread-safe and can be called concurrently.
func (tm *tokenManager) ClearCache() {
	tm.mutex.Lock()
	tm.cachedToken = nil
	tm.mutex.Unlock()

	tm.configMutex.Lock()
	tm.config = nil
	tm.configMutex.Unlock()

	// Also remove disk cache file
	cachePath := tm.getCacheFilePath()
	os.Remove(cachePath) // Ignore errors, file might not exist
}

// IsTokenCached returns true if a valid token is currently cached.
// This method can be used for diagnostics or optimization purposes.
//
// Returns:
// - bool: true if valid token is cached, false otherwise
//
// This method is thread-safe and uses a read lock for minimal
// performance impact.
func (tm *tokenManager) IsTokenCached() bool {
	tm.mutex.RLock()
	defer tm.mutex.RUnlock()

	return tm.cachedToken != nil && !tm.cachedToken.IsExpired()
}

// GetTokenExpiry returns the expiration time of the cached token.
// This method is useful for monitoring and logging purposes.
//
// Returns:
// - time.Time: token expiration time
// - bool: true if token is cached, false if no cached token
//
// If no token is cached, returns zero time and false.
func (tm *tokenManager) GetTokenExpiry() (time.Time, bool) {
	tm.mutex.RLock()
	defer tm.mutex.RUnlock()

	if tm.cachedToken == nil {
		return time.Time{}, false
	}

	expiry := time.Unix(tm.cachedToken.ExpiresAt, 0)
	return expiry, true
}
