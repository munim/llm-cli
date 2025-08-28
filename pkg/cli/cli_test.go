package cli

import (
	"os"
	"reflect"
	"testing"

	"github.com/user/copilot-cli/internal/models"
)

// TestParseArgs tests command-line argument parsing
func TestParseArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		expected    *models.CLIConfig
		expectError bool
	}{
		{
			name: "basic query",
			args: []string{"copilot-cli", "how to merge pdf files"},
			expected: &models.CLIConfig{
				Query:       "how to merge pdf files",
				Model:       "gpt-4o",
				Temperature: 0.1,
				MaxTokens:   1000,
				ConfigPath:  "~/.config/github-copilot",
				Verbose:     false,
			},
			expectError: false,
		},
		{
			name: "query with model flag",
			args: []string{"copilot-cli", "--model", "gpt-3.5-turbo", "read csv file"},
			expected: &models.CLIConfig{
				Query:       "read csv file",
				Model:       "gpt-3.5-turbo",
				Temperature: 0.1,
				MaxTokens:   1000,
				ConfigPath:  "~/.config/github-copilot",
				Verbose:     false,
			},
			expectError: false,
		},
		{
			name: "verbose flag",
			args: []string{"copilot-cli", "--verbose", "optimize database query"},
			expected: &models.CLIConfig{
				Query:       "optimize database query",
				Model:       "gpt-4o",
				Temperature: 0.1,
				MaxTokens:   1000,
				ConfigPath:  "~/.config/github-copilot",
				Verbose:     true,
			},
			expectError: false,
		},
		{
			name: "all flags",
			args: []string{
				"copilot-cli",
				"--model", "claude-3",
				"--verbose",
				"--temperature", "0.5",
				"--max-tokens", "2000",
				"--config", "/custom/config/path",
				"complex programming question",
			},
			expected: &models.CLIConfig{
				Query:       "complex programming question",
				Model:       "claude-3",
				Temperature: 0.5,
				MaxTokens:   2000,
				ConfigPath:  "/custom/config/path",
				Verbose:     true,
			},
			expectError: false,
		},
		{
			name: "short flags",
			args: []string{"copilot-cli", "-m", "gpt-4o", "-v", "-t", "0.3", "short query"},
			expected: &models.CLIConfig{
				Query:       "short query",
				Model:       "gpt-4o",
				Temperature: 0.3,
				MaxTokens:   1000,
				ConfigPath:  "~/.config/github-copilot",
				Verbose:     true,
			},
			expectError: false,
		},
		{
			name: "multiple word query",
			args: []string{"copilot-cli", "how", "to", "implement", "binary", "search", "in", "python"},
			expected: &models.CLIConfig{
				Query:       "how to implement binary search in python",
				Model:       "gpt-4o",
				Temperature: 0.1,
				MaxTokens:   1000,
				ConfigPath:  "~/.config/github-copilot",
				Verbose:     false,
			},
			expectError: false,
		},
		{
			name:        "no arguments",
			args:        []string{"copilot-cli"},
			expectError: true,
		},
		{
			name:        "empty query",
			args:        []string{"copilot-cli", ""},
			expectError: true,
		},
		{
			name:        "invalid temperature",
			args:        []string{"copilot-cli", "--temperature", "1.5", "test query"},
			expectError: true,
		},
		{
			name:        "invalid max tokens",
			args:        []string{"copilot-cli", "--max-tokens", "-100", "test query"},
			expectError: true,
		},
		{
			name:        "unknown flag",
			args:        []string{"copilot-cli", "--unknown-flag", "test query"},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := NewArgumentParser()
			config, err := parser.Parse(tt.args)

			if tt.expectError {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if config == nil {
				t.Fatal("expected config but got nil")
			}

			// Compare configurations
			if !reflect.DeepEqual(config, tt.expected) {
				t.Errorf("config mismatch:\nexpected: %+v\nactual:   %+v", tt.expected, config)
			}
		})
	}
}

// TestShowHelp tests help message generation
func TestShowHelp(t *testing.T) {
	parser := NewArgumentParser()
	help := parser.ShowHelp()

	// Help should contain key information
	expectedElements := []string{
		"Usage:",
		"copilot-cli",
		"--model",
		"--verbose",
		"--temperature",
		"--max-tokens",
		"--config",
		"--help",
		"Examples:",
		"gpt-4o",
		"gpt-3.5-turbo",
	}

	for _, element := range expectedElements {
		if !contains(help, element) {
			t.Errorf("help should contain %q but doesn't", element)
		}
	}

	// Help should not be empty
	if len(help) < 100 {
		t.Errorf("help message seems too short: %d characters", len(help))
	}
}

// TestParseArgsWithEnvironment tests environment variable support
func TestParseArgsWithEnvironment(t *testing.T) {
	tests := []struct {
		name     string
		envVars  map[string]string
		args     []string
		expected *models.CLIConfig
	}{
		{
			name: "default model from environment",
			envVars: map[string]string{
				"COPILOT_MODEL": "claude-3",
			},
			args: []string{"copilot-cli", "test query"},
			expected: &models.CLIConfig{
				Query:       "test query",
				Model:       "claude-3",
				Temperature: 0.1,
				MaxTokens:   1000,
				ConfigPath:  "~/.config/github-copilot",
				Verbose:     false,
			},
		},
		{
			name: "config path from environment",
			envVars: map[string]string{
				"COPILOT_CONFIG": "/env/config/path",
			},
			args: []string{"copilot-cli", "test query"},
			expected: &models.CLIConfig{
				Query:       "test query",
				Model:       "gpt-4o",
				Temperature: 0.1,
				MaxTokens:   1000,
				ConfigPath:  "/env/config/path",
				Verbose:     false,
			},
		},
		{
			name: "CLI flags override environment",
			envVars: map[string]string{
				"COPILOT_MODEL": "claude-3",
			},
			args: []string{"copilot-cli", "--model", "gpt-3.5-turbo", "test query"},
			expected: &models.CLIConfig{
				Query:       "test query",
				Model:       "gpt-3.5-turbo",
				Temperature: 0.1,
				MaxTokens:   1000,
				ConfigPath:  "~/.config/github-copilot",
				Verbose:     false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Set environment variables
			originalEnv := make(map[string]string)
			for key, value := range tt.envVars {
				originalEnv[key] = os.Getenv(key)
				os.Setenv(key, value)
			}

			// Restore environment after test
			defer func() {
				for key, originalValue := range originalEnv {
					if originalValue == "" {
						os.Unsetenv(key)
					} else {
						os.Setenv(key, originalValue)
					}
				}
			}()

			parser := NewArgumentParser()
			config, err := parser.Parse(tt.args)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if !reflect.DeepEqual(config, tt.expected) {
				t.Errorf("config mismatch:\nexpected: %+v\nactual:   %+v", tt.expected, config)
			}
		})
	}
}

// TestValidateConfig tests configuration validation
func TestValidateConfig(t *testing.T) {
	tests := []struct {
		name        string
		config      *models.CLIConfig
		expectError bool
	}{
		{
			name: "valid config",
			config: &models.CLIConfig{
				Query:       "test query",
				Model:       "gpt-4o",
				Temperature: 0.5,
				MaxTokens:   1000,
			},
			expectError: false,
		},
		{
			name: "empty query",
			config: &models.CLIConfig{
				Query:       "",
				Model:       "gpt-4o",
				Temperature: 0.5,
				MaxTokens:   1000,
			},
			expectError: true,
		},
		{
			name: "invalid temperature - too low",
			config: &models.CLIConfig{
				Query:       "test query",
				Model:       "gpt-4o",
				Temperature: -0.1,
				MaxTokens:   1000,
			},
			expectError: true,
		},
		{
			name: "invalid temperature - too high",
			config: &models.CLIConfig{
				Query:       "test query",
				Model:       "gpt-4o",
				Temperature: 1.1,
				MaxTokens:   1000,
			},
			expectError: true,
		},
		{
			name: "invalid max tokens",
			config: &models.CLIConfig{
				Query:       "test query",
				Model:       "gpt-4o",
				Temperature: 0.5,
				MaxTokens:   0,
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := NewArgumentParser()
			err := parser.ValidateConfig(tt.config)

			if tt.expectError && err == nil {
				t.Error("expected error but got none")
			}

			if !tt.expectError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// TestBuildCompletionRequest tests completion request building
func TestBuildCompletionRequest(t *testing.T) {
	tests := []struct {
		name     string
		config   *models.CLIConfig
		expected *models.CompletionRequest
	}{
		{
			name: "basic request",
			config: &models.CLIConfig{
				Query:       "how to sort array",
				Model:       "gpt-4o",
				Temperature: 0.1,
				MaxTokens:   1000,
			},
			expected: &models.CompletionRequest{
				Messages: []models.Message{
					{
						Role:    "user",
						Content: "how to sort array",
					},
				},
				Model:       "gpt-4o",
				Temperature: 0.1,
				MaxTokens:   1000,
				Stream:      true,
			},
		},
		{
			name: "request with custom parameters",
			config: &models.CLIConfig{
				Query:       "implement binary search",
				Model:       "gpt-3.5-turbo",
				Temperature: 0.5,
				MaxTokens:   2000,
			},
			expected: &models.CompletionRequest{
				Messages: []models.Message{
					{
						Role:    "user",
						Content: "implement binary search",
					},
				},
				Model:       "gpt-3.5-turbo",
				Temperature: 0.5,
				MaxTokens:   2000,
				Stream:      true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := NewArgumentParser()
			request := parser.BuildCompletionRequest(tt.config)

			if !reflect.DeepEqual(request, tt.expected) {
				t.Errorf("request mismatch:\nexpected: %+v\nactual:   %+v", tt.expected, request)
			}
		})
	}
}

// TestArgumentParser_EdgeCases tests edge cases and error conditions
func TestArgumentParser_EdgeCases(t *testing.T) {
	parser := NewArgumentParser()

	// Test nil arguments
	_, err := parser.Parse(nil)
	if err == nil {
		t.Error("expected error for nil arguments")
	}

	// Test empty arguments slice
	_, err = parser.Parse([]string{})
	if err == nil {
		t.Error("expected error for empty arguments")
	}

	// Test validation of nil config
	err = parser.ValidateConfig(nil)
	if err == nil {
		t.Error("expected error for nil config")
	}

	// Test building request from nil config
	request := parser.BuildCompletionRequest(nil)
	if request != nil {
		t.Error("expected nil request from nil config")
	}
}

// TestArgumentParser_ModelValidation tests model name validation
func TestArgumentParser_ModelValidation(t *testing.T) {
	tests := []struct {
		name        string
		model       string
		expectError bool
	}{
		{"valid gpt-4o", "gpt-4o", false},
		{"valid gpt-3.5-turbo", "gpt-3.5-turbo", false},
		{"valid claude-3.5-sonnet", "claude-3.5-sonnet", false},
		{"empty model", "", true},
		{"invalid model", "invalid-model-name", false}, // Should be permissive for future models
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &models.CLIConfig{
				Query:       "test query",
				Model:       tt.model,
				Temperature: 0.1,
				MaxTokens:   1000,
			}

			parser := NewArgumentParser()
			err := parser.ValidateConfig(config)

			if tt.expectError && err == nil {
				t.Error("expected error but got none")
			}

			if !tt.expectError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// Helper functions

// contains checks if a string contains a substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(substr) <= len(s) && func() bool {
			for i := 0; i <= len(s)-len(substr); i++ {
				if s[i:i+len(substr)] == substr {
					return true
				}
			}
			return false
		}()))
}

// Benchmark tests

// BenchmarkParseArgs benchmarks argument parsing performance
func BenchmarkParseArgs(b *testing.B) {
	parser := NewArgumentParser()
	args := []string{"copilot-cli", "--model", "gpt-4o", "--verbose", "how to implement quicksort"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := parser.Parse(args)
		if err != nil {
			b.Fatalf("benchmark failed: %v", err)
		}
	}
}

// BenchmarkBuildCompletionRequest benchmarks request building
func BenchmarkBuildCompletionRequest(b *testing.B) {
	parser := NewArgumentParser()
	config := &models.CLIConfig{
		Query:       "implement binary search algorithm",
		Model:       "gpt-4o",
		Temperature: 0.1,
		MaxTokens:   1000,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		request := parser.BuildCompletionRequest(config)
		if request == nil {
			b.Fatal("benchmark failed: got nil request")
		}
	}
}
