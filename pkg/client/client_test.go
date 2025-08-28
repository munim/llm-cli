package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/user/copilot-cli/internal/models"
)

// TestGitHubClient_GetToken tests token retrieval from GitHub Copilot API
func TestGitHubClient_GetToken(t *testing.T) {
	tests := []struct {
		name           string
		oauthToken     string
		serverResponse string
		serverStatus   int
		expectedToken  *models.TokenResponse
		expectedError  error
	}{
		{
			name:       "successful token request",
			oauthToken: "gho_valid_token",
			serverResponse: `{
				"token": "jwt_access_token_123",
				"expires_at": 1703980800,
				"endpoints": {
					"api": "https://api.business.githubcopilot.com",
					"origin-tracker": "https://origin-tracker.business.githubcopilot.com",
					"proxy": "https://proxy.business.githubcopilot.com",
					"telemetry": "https://telemetry.business.githubcopilot.com"
				}
			}`,
			serverStatus: http.StatusOK,
			expectedToken: &models.TokenResponse{
				Token:     "jwt_access_token_123",
				ExpiresAt: 1703980800,
			},
			expectedError: nil,
		},
		{
			name:           "authentication failure",
			oauthToken:     "gho_invalid_token",
			serverResponse: `{"message": "Bad credentials", "documentation_url": "..."}`,
			serverStatus:   http.StatusUnauthorized,
			expectedError:  models.ErrInvalidCredentials,
		},
		{
			name:           "rate limit exceeded",
			oauthToken:     "gho_rate_limited_token",
			serverResponse: `{"message": "API rate limit exceeded"}`,
			serverStatus:   http.StatusTooManyRequests,
			expectedError:  models.ErrRateLimitExceeded,
		},
		{
			name:           "server error",
			oauthToken:     "gho_valid_token",
			serverResponse: `{"message": "Internal server error"}`,
			serverStatus:   http.StatusInternalServerError,
			expectedError:  models.ErrNetworkFailure,
		},
		{
			name:           "invalid JSON response",
			oauthToken:     "gho_valid_token",
			serverResponse: `{"invalid": json}`,
			serverStatus:   http.StatusOK,
			expectedError:  models.ErrInvalidAPIResponse,
		},
		{
			name:          "empty oauth token",
			oauthToken:    "",
			expectedError: models.ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create test server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Verify request method and path
				if r.Method != http.MethodGet {
					t.Errorf("expected GET request, got %s", r.Method)
				}

				expectedPath := "/copilot_internal/v2/token"
				if r.URL.Path != expectedPath {
					t.Errorf("expected path %s, got %s", expectedPath, r.URL.Path)
				}

				// Verify authorization header
				authHeader := r.Header.Get("Authorization")
				expectedAuth := "Bearer " + tt.oauthToken
				if authHeader != expectedAuth {
					t.Errorf("expected auth header %q, got %q", expectedAuth, authHeader)
				}

				// Verify content type
				contentType := r.Header.Get("Content-Type")
				if contentType != "application/json" {
					t.Errorf("expected content type application/json, got %q", contentType)
				}

				// Send mock response
				w.WriteHeader(tt.serverStatus)
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tt.serverResponse)
			}))
			defer server.Close()

			// Create client with test server URL
			client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
			client.SetBaseURL(server.URL) // This method should exist to override base URL for testing

			// Make request
			token, err := client.GetToken(tt.oauthToken)

			// Verify error expectations
			if tt.expectedError != nil {
				if err == nil {
					t.Errorf("expected error %v but got none", tt.expectedError)
					return
				}
				if !isErrorType(err, tt.expectedError) {
					t.Errorf("expected error type %T but got %T: %v", tt.expectedError, err, err)
				}
				return
			}

			// Verify success expectations
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if token == nil {
				t.Fatal("expected token but got nil")
			}

			if token.Token != tt.expectedToken.Token {
				t.Errorf("expected token %q but got %q", tt.expectedToken.Token, token.Token)
			}

			if token.ExpiresAt != tt.expectedToken.ExpiresAt {
				t.Errorf("expected expires_at %d but got %d", tt.expectedToken.ExpiresAt, token.ExpiresAt)
			}
		})
	}
}

// TestGitHubClient_GetCompletion tests completion requests to GitHub Copilot API
func TestGitHubClient_GetCompletion(t *testing.T) {
	tests := []struct {
		name           string
		request        *models.CompletionRequest
		serverResponse string
		serverStatus   int
		isStreaming    bool
		expectedResp   *models.CompletionResponse
		expectedError  error
	}{
		{
			name: "successful completion request",
			request: &models.CompletionRequest{
				Messages: []models.Message{
					{Role: "user", Content: "How to merge PDF files?"},
				},
				Model: "gpt-4",
			},
			serverResponse: `{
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
				}
			}`,
			serverStatus: http.StatusOK,
			expectedResp: &models.CompletionResponse{
				Choices: []models.CompletionChoice{
					{
						Message: models.Message{
							Role:    "assistant",
							Content: "Use PyPDF2 library to merge PDF files.",
						},
						Index:        0,
						FinishReason: "stop",
					},
				},
				Usage: models.CompletionUsage{
					PromptTokens:     10,
					CompletionTokens: 15,
					TotalTokens:      25,
				},
			},
			expectedError: nil,
		},
		{
			name: "authentication failure",
			request: &models.CompletionRequest{
				Messages: []models.Message{
					{Role: "user", Content: "test"},
				},
				Model: "gpt-4",
			},
			serverResponse: `{"error": {"code": "authentication_failed", "message": "Invalid token"}}`,
			serverStatus:   http.StatusUnauthorized,
			expectedError:  models.ErrInvalidCredentials,
		},
		{
			name:          "nil request",
			request:       nil,
			expectedError: models.ErrEmptyQuery,
		},
		{
			name: "empty messages",
			request: &models.CompletionRequest{
				Messages: []models.Message{},
				Model:    "gpt-4",
			},
			expectedError: models.ErrEmptyQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create test server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Verify request method and path
				if r.Method != http.MethodPost {
					t.Errorf("expected POST request, got %s", r.Method)
				}

				expectedPath := "/chat/completions"
				if r.URL.Path != expectedPath {
					t.Errorf("expected path %s, got %s", expectedPath, r.URL.Path)
				}

				// Verify authorization header
				authHeader := r.Header.Get("Authorization")
				if !strings.HasPrefix(authHeader, "Bearer ") {
					t.Errorf("expected Bearer token in auth header, got %q", authHeader)
				}

				// Verify request body if we expect one
				if tt.request != nil && len(tt.request.Messages) > 0 {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Fatalf("failed to read request body: %v", err)
					}

					var req models.CompletionRequest
					if err := json.Unmarshal(body, &req); err != nil {
						t.Fatalf("failed to parse request body: %v", err)
					}

					if req.Model != tt.request.Model {
						t.Errorf("expected model %q in request, got %q", tt.request.Model, req.Model)
					}
				}

				// Send mock response
				w.WriteHeader(tt.serverStatus)
				if tt.isStreaming {
					w.Header().Set("Content-Type", "text/event-stream")
				} else {
					w.Header().Set("Content-Type", "application/json")
				}
				fmt.Fprint(w, tt.serverResponse)
			}))
			defer server.Close()

			// Create client with test server URL
			client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
			client.SetBaseURL(server.URL)

			// Create a test token response
			tokenResponse := &models.TokenResponse{
				Token: "test_token",
				Endpoints: struct {
					API           string `json:"api"`
					OriginTracker string `json:"origin-tracker"`
					Proxy         string `json:"proxy"`
					Telemetry     string `json:"telemetry"`
				}{
					API: server.URL,
				},
			}

			// Make request
			response, err := client.GetCompletion(tokenResponse, tt.request)

			// Verify error expectations
			if tt.expectedError != nil {
				if err == nil {
					t.Errorf("expected error %v but got none", tt.expectedError)
					return
				}
				if !isErrorType(err, tt.expectedError) {
					t.Errorf("expected error type %T but got %T: %v", tt.expectedError, err, err)
				}
				return
			}

			// Verify success expectations
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if response == nil {
				t.Fatal("expected response but got nil")
			}

			if len(response.Choices) != len(tt.expectedResp.Choices) {
				t.Errorf("expected %d choices but got %d", len(tt.expectedResp.Choices), len(response.Choices))
			}

			if len(response.Choices) > 0 {
				expectedChoice := tt.expectedResp.Choices[0]
				actualChoice := response.Choices[0]

				if actualChoice.Message.Content != expectedChoice.Message.Content {
					t.Errorf("expected message content %q but got %q",
						expectedChoice.Message.Content, actualChoice.Message.Content)
				}
			}
		})
	}
}

// TestGitHubClient_Timeout tests request timeout behavior
func TestGitHubClient_Timeout(t *testing.T) {
	// Create server that delays response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"token": "delayed_token", "expires_at": 1703980800}`)
	}))
	defer server.Close()

	// Create client with very short timeout
	httpClient := &http.Client{Timeout: 50 * time.Millisecond}
	client := NewGitHubClient(httpClient)
	client.SetBaseURL(server.URL)

	// Request should timeout
	_, err := client.GetToken("gho_test_token")
	if err == nil {
		t.Error("expected timeout error but got none")
	}

	// Error should be network-related
	if !isErrorType(err, models.ErrNetworkFailure) {
		t.Errorf("expected network failure error but got: %v", err)
	}
}

// TestGitHubClient_RetryLogic tests retry behavior on transient failures
func TestGitHubClient_RetryLogic(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++

		// Fail first two attempts, succeed on third
		if callCount < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"message": "Service temporarily unavailable"}`)
			return
		}

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"token": "retry_token", "expires_at": 1703980800}`)
	}))
	defer server.Close()

	client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
	client.SetBaseURL(server.URL)
	client.SetRetryConfig(3, 10*time.Millisecond) // 3 retries, 10ms delay

	token, err := client.GetToken("gho_test_token")
	if err != nil {
		t.Errorf("expected success after retries but got error: %v", err)
		return
	}

	if token.Token != "retry_token" {
		t.Errorf("expected retry_token but got %q", token.Token)
	}

	if callCount != 3 {
		t.Errorf("expected 3 API calls but got %d", callCount)
	}
}

// TestGitHubClient_RequestHeaders tests proper HTTP headers
func TestGitHubClient_RequestHeaders(t *testing.T) {
	expectedHeaders := map[string]string{
		"User-Agent":   "copilot-cli/1.0",
		"Accept":       "application/json",
		"Content-Type": "application/json",
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify headers
		for header, expectedValue := range expectedHeaders {
			actualValue := r.Header.Get(header)
			if actualValue != expectedValue {
				t.Errorf("expected header %s: %q but got %q", header, expectedValue, actualValue)
			}
		}

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"token": "header_test_token", "expires_at": 1703980800}`)
	}))
	defer server.Close()

	client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
	client.SetBaseURL(server.URL)

	_, err := client.GetToken("gho_test_token")
	if err != nil {
		t.Errorf("request failed: %v", err)
	}
}

// TestGitHubClient_ConcurrentRequests tests thread safety
func TestGitHubClient_ConcurrentRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Add small delay to increase chance of race conditions
		time.Sleep(10 * time.Millisecond)

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"token": "concurrent_token", "expires_at": 1703980800}`)
	}))
	defer server.Close()

	client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
	client.SetBaseURL(server.URL)

	// Start multiple concurrent requests
	const numRequests = 10
	tokenChan := make(chan string, numRequests)
	errChan := make(chan error, numRequests)

	for i := 0; i < numRequests; i++ {
		go func() {
			token, err := client.GetToken("gho_concurrent_token")
			if err != nil {
				errChan <- err
				return
			}
			tokenChan <- token.Token
		}()
	}

	// Collect results
	for i := 0; i < numRequests; i++ {
		select {
		case token := <-tokenChan:
			if token != "concurrent_token" {
				t.Errorf("expected concurrent_token but got %q", token)
			}
		case err := <-errChan:
			t.Errorf("concurrent request failed: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("timeout waiting for concurrent requests")
		}
	}
}

// TestGitHubClient_Context tests context cancellation
func TestGitHubClient_Context(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify context is passed to request
		if r.Context() == context.Background() {
			t.Error("expected custom context but got background context")
		}

		// Long delay to test cancellation
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"token": "context_token", "expires_at": 1703980800}`)
	}))
	defer server.Close()

	client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
	client.SetBaseURL(server.URL)

	// Create context that cancels quickly
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := client.GetTokenWithContext(ctx, "gho_test_token")
	if err == nil {
		t.Error("expected context cancellation error but got none")
	}

	// Should be a context cancellation error or network failure containing context error
	if err != context.DeadlineExceeded && !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("expected context deadline exceeded error but got: %v", err)
	}
}

// Helper functions for testing

// isErrorType checks if an error is of a specific type or wraps that type
func isErrorType(err, target error) bool {
	if err == nil || target == nil {
		return err == target
	}

	// Check if it's the exact same error
	if err == target {
		return true
	}

	// Check if the error message contains the target error message
	return strings.Contains(err.Error(), target.Error())
}

// Benchmark tests

// BenchmarkGitHubClient_GetToken benchmarks token requests
func BenchmarkGitHubClient_GetToken(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"token": "benchmark_token", "expires_at": 1703980800}`)
	}))
	defer server.Close()

	client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
	client.SetBaseURL(server.URL)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := client.GetToken("gho_benchmark_token")
		if err != nil {
			b.Fatalf("benchmark failed: %v", err)
		}
	}
}

// BenchmarkGitHubClient_GetCompletion benchmarks completion requests
func BenchmarkGitHubClient_GetCompletion(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{
			"choices": [{
				"message": {"role": "assistant", "content": "benchmark response"},
				"index": 0,
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 5, "completion_tokens": 2, "total_tokens": 7}
		}`)
	}))
	defer server.Close()

	client := NewGitHubClient(&http.Client{Timeout: 5 * time.Second})
	client.SetBaseURL(server.URL)

	request := &models.CompletionRequest{
		Messages: []models.Message{
			{Role: "user", Content: "test"},
		},
		Model: "gpt-4",
	}

	// Create a test token response
	tokenResponse := &models.TokenResponse{
		Token: "test_token",
		Endpoints: struct {
			API           string `json:"api"`
			OriginTracker string `json:"origin-tracker"`
			Proxy         string `json:"proxy"`
			Telemetry     string `json:"telemetry"`
		}{
			API: server.URL,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := client.GetCompletion(tokenResponse, request)
		if err != nil {
			b.Fatalf("benchmark failed: %v", err)
		}
	}
}
