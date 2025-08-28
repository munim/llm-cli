package models

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

// TestGitHubAppsConfigSerialization tests JSON serialization/deserialization
func TestGitHubAppsConfigSerialization(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected GitHubAppsConfig
		wantErr  bool
	}{
		{
			name: "valid config",
			input: `{
				"github.com:Iv23ctxxxxxxxxr5mv": {
					"oauth_token": "ghu_test_token",
					"user": "testuser_XXXXX",
					"githubAppId": "Iv23ctxxxxxxxxr5mv"
				}
			}`,
			expected: GitHubAppsConfig{
				"github.com:Iv23ctxxxxxxxxr5mv": GitHubOAuthConfig{
					OAuthToken:  "ghu_test_token",
					User:        "testuser_XXXXX",
					GitHubAppID: "Iv23ctxxxxxxxxr5mv",
				},
			},
			wantErr: false,
		},
		{
			name:    "invalid JSON",
			input:   `{"invalid": json}`,
			wantErr: true,
		},
		{
			name: "valid config with simple github.com key",
			input: `{
				"github.com": {
					"oauth_token": "ghu_simple_token",
					"user": "simpleuser",
					"githubAppId": "Iv1234567890"
				}
			}`,
			expected: GitHubAppsConfig{
				"github.com": GitHubOAuthConfig{
					OAuthToken:  "ghu_simple_token",
					User:        "simpleuser",
					GitHubAppID: "Iv1234567890",
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config GitHubAppsConfig
			err := json.Unmarshal([]byte(tt.input), &config)

			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			// Compare using reflect.DeepEqual for map structures
			if !reflect.DeepEqual(config, tt.expected) {
				t.Errorf("Config mismatch: got %+v, want %+v", config, tt.expected)
			}
		})
	}
}

// TestTokenResponseIsExpired tests token expiration logic
func TestTokenResponseIsExpired(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name      string
		expiresAt int64
		expected  bool
	}{
		{
			name:      "not expired",
			expiresAt: now.Add(time.Hour).Unix(),
			expected:  false,
		},
		{
			name:      "expired",
			expiresAt: now.Add(-time.Hour).Unix(),
			expected:  true,
		},
		{
			name:      "expires now",
			expiresAt: now.Unix(),
			expected:  true, // Should be considered expired if exactly at expiry time
		},
		{
			name:      "expires in 1 second",
			expiresAt: now.Add(time.Second).Unix(),
			expected:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := &TokenResponse{
				Token:     "test_token",
				ExpiresAt: tt.expiresAt,
			}

			result := token.IsExpired()
			if result != tt.expected {
				t.Errorf("IsExpired() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestCompletionRequestSerialization tests API request serialization
func TestCompletionRequestSerialization(t *testing.T) {
	request := CompletionRequest{
		Messages: []Message{
			{Role: "user", Content: "How to merge PDF files?"},
		},
		Model:       "gpt-4",
		Temperature: 0.1,
		MaxTokens:   1000,
		Stream:      true,
	}

	data, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	var unmarshaled CompletionRequest
	err = json.Unmarshal(data, &unmarshaled)
	if err != nil {
		t.Fatalf("failed to unmarshal request: %v", err)
	}

	if unmarshaled.Model != request.Model {
		t.Errorf("Model mismatch: got %q, want %q", unmarshaled.Model, request.Model)
	}

	if len(unmarshaled.Messages) != len(request.Messages) {
		t.Errorf("Messages length mismatch: got %d, want %d",
			len(unmarshaled.Messages), len(request.Messages))
	}

	if unmarshaled.Messages[0].Content != request.Messages[0].Content {
		t.Errorf("Message content mismatch: got %q, want %q",
			unmarshaled.Messages[0].Content, request.Messages[0].Content)
	}
}

// TestCompletionResponseDeserialization tests API response parsing
func TestCompletionResponseDeserialization(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantErr  bool
		validate func(*testing.T, CompletionResponse)
	}{
		{
			name: "successful response",
			input: `{
				"choices": [{
					"message": {
						"role": "assistant",
						"content": "Use PyPDF2 library to merge PDF files."
					},
					"index": 0,
					"finish_reason": "stop"
				}],
				"usage": {
					"prompt_tokens": 10,
					"completion_tokens": 15,
					"total_tokens": 25
				},
				"model": "gpt-4"
			}`,
			wantErr: false,
			validate: func(t *testing.T, response CompletionResponse) {
				if len(response.Choices) != 1 {
					t.Errorf("Expected 1 choice, got %d", len(response.Choices))
				}

				if response.Choices[0].Message.Role != "assistant" {
					t.Errorf("Expected role 'assistant', got %q", response.Choices[0].Message.Role)
				}

				if response.Usage.TotalTokens != 25 {
					t.Errorf("Expected total tokens 25, got %d", response.Usage.TotalTokens)
				}

				if response.Model != "gpt-4" {
					t.Errorf("Expected model 'gpt-4', got %q", response.Model)
				}
			},
		},
		{
			name: "error response",
			input: `{
				"error": {
					"code": "rate_limit_exceeded",
					"message": "Rate limit exceeded",
					"type": "api_error"
				}
			}`,
			wantErr: false,
			validate: func(t *testing.T, response CompletionResponse) {
				if response.Error == nil {
					t.Error("Expected error field to be set")
					return
				}

				if response.Error.Code != "rate_limit_exceeded" {
					t.Errorf("Expected error code 'rate_limit_exceeded', got %q", response.Error.Code)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var response CompletionResponse
			err := json.Unmarshal([]byte(tt.input), &response)

			if tt.wantErr && err == nil {
				t.Error("expected error but got none")
				return
			}

			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if tt.validate != nil {
				tt.validate(t, response)
			}
		})
	}
}

// TestAPIErrorInterface tests APIError error interface implementation
func TestAPIErrorInterface(t *testing.T) {
	apiErr := &APIError{
		Code:    "authentication_error",
		Message: "Invalid token",
		Type:    "auth_error",
	}

	// Test that APIError implements error interface
	var err error = apiErr
	if err.Error() != "Invalid token" {
		t.Errorf("Error() returned %q, want %q", err.Error(), "Invalid token")
	}
}

// TestCLIConfigValidation tests CLI configuration validation
func TestCLIConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  CLIConfig
		wantErr error
	}{
		{
			name: "empty model",
			config: CLIConfig{
				Query:       "test query",
				Model:       "",
				Temperature: 0.5,
				MaxTokens:   1000,
			},
			wantErr: errors.New("model cannot be empty"),
		},
		{
			name: "invalid temperature - too low",
			config: CLIConfig{
				Query:       "test query",
				Model:       "gpt-4",
				Temperature: -0.1,
				MaxTokens:   1000,
			},
			wantErr: errors.New("temperature must be between 0.0 and 1.0"),
		},
		{
			name: "empty query",
			config: CLIConfig{
				Query:       "",
				Model:       "gpt-4",
				Temperature: 0.1,
				MaxTokens:   1000,
			},
			wantErr: ErrEmptyQuery,
		},
		{
			name: "invalid temperature - too high",
			config: CLIConfig{
				Query:       "test query",
				Model:       "gpt-4",
				Temperature: 1.1,
				MaxTokens:   1000,
			},
			wantErr: errors.New("temperature must be between 0.0 and 1.0"),
		},
		{
			name: "invalid max tokens",
			config: CLIConfig{
				Query:       "test query",
				Model:       "gpt-4",
				Temperature: 0.1,
				MaxTokens:   0,
			},
			wantErr: errors.New("max_tokens must be positive"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr == nil && err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			if tt.wantErr != nil && err == nil {
				t.Errorf("expected error %v but got none", tt.wantErr)
			}

			if tt.wantErr != nil && err != nil && err.Error() != tt.wantErr.Error() {
				// For specific error checking, we need to validate error messages
				if tt.wantErr == ErrEmptyQuery && err != ErrEmptyQuery {
					t.Errorf("expected error %v but got %v", tt.wantErr, err)
				}
			}
		})
	}
}

// TestGetDefaultConfig tests default configuration values
func TestGetDefaultConfig(t *testing.T) {
	config := GetDefaultConfig()

	expectedDefaults := map[string]interface{}{
		"Model":       "gpt-4o",
		"Temperature": float32(0.1),
		"MaxTokens":   1000,
		"ConfigPath":  "~/.config/github-copilot",
		"Verbose":     false,
	}

	if config.Model != expectedDefaults["Model"] {
		t.Errorf("Default model: got %q, want %q", config.Model, expectedDefaults["Model"])
	}

	if config.Temperature != expectedDefaults["Temperature"] {
		t.Errorf("Default temperature: got %f, want %f", config.Temperature, expectedDefaults["Temperature"])
	}

	if config.MaxTokens != expectedDefaults["MaxTokens"] {
		t.Errorf("Default max tokens: got %d, want %d", config.MaxTokens, expectedDefaults["MaxTokens"])
	}

	if config.ConfigPath != expectedDefaults["ConfigPath"] {
		t.Errorf("Default config path: got %q, want %q", config.ConfigPath, expectedDefaults["ConfigPath"])
	}

	if config.Verbose != expectedDefaults["Verbose"] {
		t.Errorf("Default verbose: got %t, want %t", config.Verbose, expectedDefaults["Verbose"])
	}

	// Test that default config validates correctly
	config.Query = "test query"
	if err := config.Validate(); err != nil {
		t.Errorf("Default config should validate successfully, got error: %v", err)
	}
}

// TestErrorConstants tests that error constants are properly defined
func TestErrorConstants(t *testing.T) {
	errors := map[string]error{
		"ErrConfigNotFound":     ErrConfigNotFound,
		"ErrInvalidCredentials": ErrInvalidCredentials,
		"ErrNetworkFailure":     ErrNetworkFailure,
		"ErrInvalidAPIResponse": ErrInvalidAPIResponse,
		"ErrRateLimitExceeded":  ErrRateLimitExceeded,
		"ErrEmptyQuery":         ErrEmptyQuery,
	}

	for name, err := range errors {
		if err == nil {
			t.Errorf("%s should not be nil", name)
		}

		if err.Error() == "" {
			t.Errorf("%s should have non-empty error message", name)
		}
	}
}

// BenchmarkTokenResponseIsExpired benchmarks the token expiration check
func BenchmarkTokenResponseIsExpired(b *testing.B) {
	token := &TokenResponse{
		Token:     "test_token",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = token.IsExpired()
	}
}

// BenchmarkCLIConfigValidation benchmarks configuration validation
func BenchmarkCLIConfigValidation(b *testing.B) {
	config := &CLIConfig{
		Query:       "test query",
		Model:       "gpt-4",
		Temperature: 0.1,
		MaxTokens:   1000,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = config.Validate()
	}
}
