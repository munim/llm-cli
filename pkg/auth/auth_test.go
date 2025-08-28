package auth

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/user/copilot-cli/internal/models"
)

// TestTokenManager_GetAccessToken tests the main token retrieval functionality
// This test drives the design of our TokenManager interface
func TestTokenManager_GetAccessToken(t *testing.T) {
	tests := []struct {
		name            string
		setupConfig     func(string) error
		expectedError   error
		expectedToken   string
		mockAPIResponse *models.TokenResponse
		mockAPIError    error
	}{
		{
			name: "successful token retrieval",
			setupConfig: func(configDir string) error {
				return createValidConfig(configDir, "gho_valid_token")
			},
			mockAPIResponse: &models.TokenResponse{
				Token:     "jwt_access_token_123",
				ExpiresAt: time.Now().Add(time.Hour).Unix(),
			},
			expectedToken: "jwt_access_token_123",
			expectedError: nil,
		},
		{
			name: "config file not found",
			setupConfig: func(configDir string) error {
				// Don't create config file
				return nil
			},
			expectedError: models.ErrConfigNotFound,
		},
		{
			name: "invalid config file format",
			setupConfig: func(configDir string) error {
				return createInvalidConfig(configDir)
			},
			expectedError: models.ErrInvalidCredentials,
		},
		{
			name: "empty oauth token",
			setupConfig: func(configDir string) error {
				return createValidConfig(configDir, "")
			},
			expectedError: models.ErrInvalidCredentials,
		},
		{
			name: "API authentication failure",
			setupConfig: func(configDir string) error {
				return createValidConfig(configDir, "gho_invalid_token")
			},
			mockAPIError:  models.ErrInvalidCredentials,
			expectedError: models.ErrInvalidCredentials,
		},
		{
			name: "network failure",
			setupConfig: func(configDir string) error {
				return createValidConfig(configDir, "gho_valid_token")
			},
			mockAPIError:  models.ErrNetworkFailure,
			expectedError: models.ErrNetworkFailure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary config directory
			configDir := t.TempDir()
			// Create temporary cache directory
			cacheDir := t.TempDir()

			// Setup config based on test case
			if err := tt.setupConfig(configDir); err != nil {
				t.Fatalf("failed to setup config: %v", err)
			}

			// Create mock HTTP client
			mockClient := &MockHTTPClient{
				response: tt.mockAPIResponse,
				err:      tt.mockAPIError,
			}

			// Create TokenManager with mock client and temp cache dir
			manager := NewTokenManagerWithCacheDir(configDir, cacheDir, mockClient)

			// Attempt to get access token
			token, err := manager.GetAccessToken()

			// Verify error expectations
			if tt.expectedError != nil {
				if err == nil {
					t.Errorf("expected error %v but got none", tt.expectedError)
					return
				}
				if !errors.Is(err, tt.expectedError) {
					t.Errorf("expected error %v but got %v", tt.expectedError, err)
				}
				return
			}

			// Verify success expectations
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if token != tt.expectedToken {
				t.Errorf("expected token %q but got %q", tt.expectedToken, token)
			}
		})
	}
}

// TestTokenManager_GetAccessToken_Caching tests token caching behavior
func TestTokenManager_GetAccessToken_Caching(t *testing.T) {
	configDir := t.TempDir()
	cacheDir := t.TempDir()
	if err := createValidConfig(configDir, "gho_valid_token"); err != nil {
		t.Fatalf("failed to create config: %v", err)
	}

	validToken := &models.TokenResponse{
		Token:     "cached_token_123",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}

	mockClient := &MockHTTPClient{
		response:  validToken,
		callCount: 0,
	}

	manager := NewTokenManagerWithCacheDir(configDir, cacheDir, mockClient)

	// First call should hit API
	token1, err := manager.GetAccessToken()
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}

	if mockClient.callCount != 1 {
		t.Errorf("expected 1 API call, got %d", mockClient.callCount)
	}

	// Second call should use cache
	token2, err := manager.GetAccessToken()
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}

	if mockClient.callCount != 1 {
		t.Errorf("expected 1 API call (cached), got %d", mockClient.callCount)
	}

	if token1 != token2 {
		t.Errorf("tokens should be identical: %q vs %q", token1, token2)
	}
}

// TestTokenManager_GetAccessToken_ExpiredToken tests token refresh behavior
func TestTokenManager_GetAccessToken_ExpiredToken(t *testing.T) {
	configDir := t.TempDir()
	cacheDir := t.TempDir()
	if err := createValidConfig(configDir, "gho_valid_token"); err != nil {
		t.Fatalf("failed to create config: %v", err)
	}

	expiredToken := &models.TokenResponse{
		Token:     "expired_token",
		ExpiresAt: time.Now().Add(-time.Hour).Unix(), // Expired 1 hour ago
	}

	freshToken := &models.TokenResponse{
		Token:     "fresh_token",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}

	mockClient := &MockHTTPClient{
		responses: []*models.TokenResponse{expiredToken, freshToken},
		callCount: 0,
	}

	manager := NewTokenManagerWithCacheDir(configDir, cacheDir, mockClient)

	// First call gets expired token
	_, err := manager.GetAccessToken()
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}

	// Second call should refresh expired token
	token, err := manager.GetAccessToken()
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}

	if mockClient.callCount != 2 {
		t.Errorf("expected 2 API calls (refresh), got %d", mockClient.callCount)
	}

	if token != "fresh_token" {
		t.Errorf("expected fresh token, got %q", token)
	}
}

// TestTokenManager_LoadConfig tests configuration loading
func TestTokenManager_LoadConfig(t *testing.T) {
	tests := []struct {
		name           string
		setupConfig    func(string) error
		expectedError  error
		validateConfig func(*testing.T, *models.GitHubAppsConfig)
	}{
		{
			name: "valid config",
			setupConfig: func(configDir string) error {
				return createValidConfig(configDir, "gho_test_token")
			},
			expectedError: nil,
			validateConfig: func(t *testing.T, config *models.GitHubAppsConfig) {
				githubConfig, found := config.GetGitHubConfig()
				if !found {
					t.Error("expected to find GitHub config")
					return
				}
				if githubConfig.OAuthToken != "gho_test_token" {
					t.Errorf("expected token 'gho_test_token', got %q", githubConfig.OAuthToken)
				}
			},
		},
		{
			name: "config file missing",
			setupConfig: func(configDir string) error {
				return nil // Don't create config
			},
			expectedError: models.ErrConfigNotFound,
		},
		{
			name: "malformed JSON",
			setupConfig: func(configDir string) error {
				return createInvalidConfig(configDir)
			},
			expectedError: models.ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configDir := t.TempDir()
			if err := tt.setupConfig(configDir); err != nil {
				t.Fatalf("failed to setup config: %v", err)
			}

			manager := NewTokenManagerWithCacheDir(configDir, t.TempDir(), nil)
			config, err := manager.LoadConfig()

			if tt.expectedError != nil {
				if err == nil {
					t.Errorf("expected error %v but got none", tt.expectedError)
					return
				}
				if !errors.Is(err, tt.expectedError) {
					t.Errorf("expected error %v but got %v", tt.expectedError, err)
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if tt.validateConfig != nil {
				tt.validateConfig(t, config)
			}
		})
	}
}

// TestTokenManager_ConcurrentAccess tests thread safety
func TestTokenManager_ConcurrentAccess(t *testing.T) {
	configDir := t.TempDir()
	if err := createValidConfig(configDir, "gho_concurrent_token"); err != nil {
		t.Fatalf("failed to create config: %v", err)
	}

	mockResponse := &models.TokenResponse{
		Token:     "concurrent_token",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}

	mockClient := &MockHTTPClient{
		response:  mockResponse,
		callCount: 0,
	}

	manager := NewTokenManagerWithCacheDir(configDir, t.TempDir(), mockClient)

	// Start multiple goroutines
	const numGoroutines = 10
	tokenChan := make(chan string, numGoroutines)
	errChan := make(chan error, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			token, err := manager.GetAccessToken()
			if err != nil {
				errChan <- err
				return
			}
			tokenChan <- token
		}()
	}

	// Collect results
	tokens := make([]string, 0, numGoroutines)
	for i := 0; i < numGoroutines; i++ {
		select {
		case token := <-tokenChan:
			tokens = append(tokens, token)
		case err := <-errChan:
			t.Errorf("goroutine failed: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("timeout waiting for goroutines")
		}
	}

	// Verify all tokens are identical (cached)
	expectedToken := "concurrent_token"
	for i, token := range tokens {
		if token != expectedToken {
			t.Errorf("goroutine %d got token %q, expected %q", i, token, expectedToken)
		}
	}

	// Should only make one API call due to caching
	if mockClient.callCount != 1 {
		t.Errorf("expected 1 API call (concurrent caching), got %d", mockClient.callCount)
	}
}

// TestTokenManager_GetTokenResponse tests the GetTokenResponse method
func TestTokenManager_GetTokenResponse(t *testing.T) {
	tests := []struct {
		name             string
		setupConfig      func(string) error
		expectedError    error
		mockAPIResponse  *models.TokenResponse
		mockAPIError     error
		validateResponse func(*testing.T, *models.TokenResponse)
	}{
		{
			name: "successful token response retrieval",
			setupConfig: func(configDir string) error {
				return createValidConfig(configDir, "gho_valid_token")
			},
			mockAPIResponse: &models.TokenResponse{
				Token:     "jwt_access_token_123",
				ExpiresAt: time.Now().Add(time.Hour).Unix(),
				Endpoints: struct {
					API           string `json:"api"`
					OriginTracker string `json:"origin-tracker"`
					Proxy         string `json:"proxy"`
					Telemetry     string `json:"telemetry"`
				}{
					API:           "https://api.business.githubcopilot.com",
					OriginTracker: "https://origin-tracker.business.githubcopilot.com",
					Proxy:         "https://proxy.business.githubcopilot.com",
					Telemetry:     "https://telemetry.business.githubcopilot.com",
				},
			},
			expectedError: nil,
			validateResponse: func(t *testing.T, response *models.TokenResponse) {
				if response.Token != "jwt_access_token_123" {
					t.Errorf("expected token 'jwt_access_token_123', got %q", response.Token)
				}
				if response.Endpoints.API != "https://api.business.githubcopilot.com" {
					t.Errorf("expected API endpoint 'https://api.business.githubcopilot.com', got %q", response.Endpoints.API)
				}
			},
		},
		{
			name: "config file not found",
			setupConfig: func(configDir string) error {
				// Don't create config file
				return nil
			},
			expectedError: models.ErrConfigNotFound,
		},
		{
			name: "API authentication failure",
			setupConfig: func(configDir string) error {
				return createValidConfig(configDir, "gho_invalid_token")
			},
			mockAPIError:  models.ErrInvalidCredentials,
			expectedError: models.ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary config directory
			configDir := t.TempDir()

			// Setup config based on test case
			if err := tt.setupConfig(configDir); err != nil {
				t.Fatalf("failed to setup config: %v", err)
			}

			// Create mock HTTP client
			mockClient := &MockHTTPClient{
				response: tt.mockAPIResponse,
				err:      tt.mockAPIError,
			}

			// Create TokenManager with mock client
			manager := NewTokenManagerWithCacheDir(configDir, t.TempDir(), mockClient)

			// Attempt to get token response
			response, err := manager.GetTokenResponse()

			// Verify error expectations
			if tt.expectedError != nil {
				if err == nil {
					t.Errorf("expected error %v but got none", tt.expectedError)
					return
				}
				if !errors.Is(err, tt.expectedError) {
					t.Errorf("expected error %v but got %v", tt.expectedError, err)
				}
				return
			}

			// Verify success expectations
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if response == nil {
				t.Error("expected response but got nil")
				return
			}

			if tt.validateResponse != nil {
				tt.validateResponse(t, response)
			}
		})
	}
}

// Helper functions for test setup

// MockHTTPClient implements the HTTPClient interface for testing
type MockHTTPClient struct {
	response  *models.TokenResponse
	responses []*models.TokenResponse // For sequential responses
	err       error
	callCount int
}

func (m *MockHTTPClient) GetToken(oauthToken string) (*models.TokenResponse, error) {
	m.callCount++

	if m.err != nil {
		return nil, m.err
	}

	if len(m.responses) > 0 {
		if m.callCount <= len(m.responses) {
			return m.responses[m.callCount-1], nil
		}
		// Return last response if we run out
		return m.responses[len(m.responses)-1], nil
	}

	return m.response, nil
}

// createValidConfig creates a valid apps.json configuration file
func createValidConfig(configDir, oauthToken string) error {
	configFile := filepath.Join(configDir, "apps.json")

	config := `{
		"github.com:Iv23ctxxxxxxxxr5mv": {
			"oauth_token": "` + oauthToken + `",
			"user": "testuser_XXXXX",
			"githubAppId": "Iv23ctxxxxxxxxr5mv"
		}
	}`

	return os.WriteFile(configFile, []byte(config), 0644)
}

// createInvalidConfig creates an invalid apps.json file
func createInvalidConfig(configDir string) error {
	configFile := filepath.Join(configDir, "apps.json")
	invalidJSON := `{"invalid": json format}`
	return os.WriteFile(configFile, []byte(invalidJSON), 0644)
}

// Benchmark tests

// BenchmarkTokenManager_GetAccessToken benchmarks token retrieval
func BenchmarkTokenManager_GetAccessToken(b *testing.B) {
	configDir := b.TempDir()
	if err := createValidConfig(configDir, "gho_benchmark_token"); err != nil {
		b.Fatalf("failed to create config: %v", err)
	}

	mockResponse := &models.TokenResponse{
		Token:     "benchmark_token",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}

	mockClient := &MockHTTPClient{response: mockResponse}
	manager := NewTokenManagerWithCacheDir(configDir, b.TempDir(), mockClient)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := manager.GetAccessToken()
		if err != nil {
			b.Fatalf("benchmark failed: %v", err)
		}
	}
}

// TestTokenManager_DiskCaching tests disk-based token caching across process restarts
func TestTokenManager_DiskCaching(t *testing.T) {
	configDir := t.TempDir()
	cacheDir := t.TempDir()
	if err := createValidConfig(configDir, "gho_valid_token"); err != nil {
		t.Fatalf("failed to create config: %v", err)
	}

	// Create first manager instance and get token
	validToken := &models.TokenResponse{
		Token:     "disk_cached_token_123",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
		Endpoints: struct {
			API           string `json:"api"`
			OriginTracker string `json:"origin-tracker"`
			Proxy         string `json:"proxy"`
			Telemetry     string `json:"telemetry"`
		}{
			API: "https://api.business.githubcopilot.com",
		},
	}

	mockClient1 := &MockHTTPClient{
		response:  validToken,
		callCount: 0,
	}

	manager1 := NewTokenManagerWithCacheDir(configDir, cacheDir, mockClient1)

	// First call should hit API and cache to disk
	token1, err := manager1.GetAccessToken()
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}

	if mockClient1.callCount != 1 {
		t.Errorf("expected 1 API call, got %d", mockClient1.callCount)
	}

	if token1 != "disk_cached_token_123" {
		t.Errorf("expected token 'disk_cached_token_123', got %q", token1)
	}

	// Create second manager instance (simulating process restart)
	mockClient2 := &MockHTTPClient{
		response:  &models.TokenResponse{Token: "should_not_be_called"},
		callCount: 0,
	}

	manager2 := NewTokenManagerWithCacheDir(configDir, cacheDir, mockClient2)

	// Second manager should load token from disk cache without API call
	token2, err := manager2.GetAccessToken()
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}

	if mockClient2.callCount != 0 {
		t.Errorf("expected 0 API calls (disk cache), got %d", mockClient2.callCount)
	}

	if token2 != "disk_cached_token_123" {
		t.Errorf("expected token 'disk_cached_token_123' from disk cache, got %q", token2)
	}

	// Verify tokens are identical
	if token1 != token2 {
		t.Errorf("tokens should be identical across manager instances: %q vs %q", token1, token2)
	}

	// Test GetTokenResponse as well
	tokenResponse, err := manager2.GetTokenResponse()
	if err != nil {
		t.Fatalf("GetTokenResponse failed: %v", err)
	}

	if tokenResponse.Token != "disk_cached_token_123" {
		t.Errorf("expected token response 'disk_cached_token_123', got %q", tokenResponse.Token)
	}

	if tokenResponse.Endpoints.API != "https://api.business.githubcopilot.com" {
		t.Errorf("expected API endpoint preserved from disk cache, got %q", tokenResponse.Endpoints.API)
	}

	// Still should have no additional API calls
	if mockClient2.callCount != 0 {
		t.Errorf("expected 0 API calls after GetTokenResponse (disk cache), got %d", mockClient2.callCount)
	}
}

// TestTokenManager_DiskCacheExpiration tests expired token cleanup from disk
func TestTokenManager_DiskCacheExpiration(t *testing.T) {
	configDir := t.TempDir()
	cacheDir := t.TempDir()
	if err := createValidConfig(configDir, "gho_valid_token"); err != nil {
		t.Fatalf("failed to create config: %v", err)
	}

	// Create manager with expired token
	expiredToken := &models.TokenResponse{
		Token:     "expired_disk_token",
		ExpiresAt: time.Now().Add(-time.Hour).Unix(), // Expired
	}

	freshToken := &models.TokenResponse{
		Token:     "fresh_token_after_expired",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}

	mockClient1 := &MockHTTPClient{
		response:  expiredToken,
		callCount: 0,
	}

	manager1 := NewTokenManagerWithCacheDir(configDir, cacheDir, mockClient1)

	// First call caches expired token to disk
	_, err := manager1.GetAccessToken()
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}

	// Create second manager with fresh token response
	mockClient2 := &MockHTTPClient{
		response:  freshToken,
		callCount: 0,
	}

	manager2 := NewTokenManagerWithCacheDir(configDir, cacheDir, mockClient2)

	// Second manager should detect expired disk cache and fetch fresh token
	token, err := manager2.GetAccessToken()
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}

	if mockClient2.callCount != 1 {
		t.Errorf("expected 1 API call (expired cache), got %d", mockClient2.callCount)
	}

	if token != "fresh_token_after_expired" {
		t.Errorf("expected fresh token, got %q", token)
	}
}
