package formatter

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/user/copilot-cli/internal/models"
)

// TestResponseFormatter_Format tests basic response formatting
func TestResponseFormatter_Format(t *testing.T) {
	tests := []struct {
		name        string
		response    *models.CompletionResponse
		verbose     bool
		expected    []string // Parts that should be in the output
		notExpected []string // Parts that should NOT be in the output
	}{
		{
			name: "simple code response",
			response: &models.CompletionResponse{
				Choices: []models.CompletionChoice{
					{
						Message: models.Message{
							Role:    "assistant",
							Content: "To merge PDF files, use PyPDF2:\n\n```python\nfrom PyPDF2 import PdfMerger\nmerger = PdfMerger()\nmerger.append('file1.pdf')\nmerger.write('output.pdf')\n```",
						},
						FinishReason: "stop",
					},
				},
			},
			verbose: false,
			expected: []string{
				"To merge PDF files, use PyPDF2:",
				"PdfMerger",
				"file1.pdf",
				"output.pdf",
			},
			notExpected: []string{},
		},
		{
			name: "verbose output with usage stats",
			response: &models.CompletionResponse{
				Choices: []models.CompletionChoice{
					{
						Message: models.Message{
							Role:    "assistant",
							Content: "Here's a simple solution:\n\n```bash\nls -la\n```",
						},
						FinishReason: "stop",
					},
				},
				Usage: models.CompletionUsage{
					PromptTokens:     5,
					CompletionTokens: 8,
					TotalTokens:      13,
				},
				Model: "gpt-4",
			},
			verbose: true,
			expected: []string{
				"Here's a simple solution:",
				"ls",
				"-la",
				"Token usage:",
				"5 prompt + 8 completion = 13 total",
				"Model: gpt-4",
			},
			notExpected: []string{},
		},
		{
			name: "response with no code blocks",
			response: &models.CompletionResponse{
				Choices: []models.CompletionChoice{
					{
						Message: models.Message{
							Role:    "assistant",
							Content: "This is a plain text response without code blocks. It should still be formatted nicely.",
						},
						FinishReason: "stop",
					},
				},
			},
			verbose: false,
			expected: []string{
				"This is a plain text response without code blocks.",
			},
			notExpected: []string{},
		},
		{
			name: "empty response",
			response: &models.CompletionResponse{
				Choices: []models.CompletionChoice{},
			},
			verbose: false,
			expected: []string{
				"No response received",
			},
			notExpected: []string{},
		},
		{
			name: "multiple choice response (should use first)",
			response: &models.CompletionResponse{
				Choices: []models.CompletionChoice{
					{
						Message: models.Message{
							Role:    "assistant",
							Content: "First choice response",
						},
					},
					{
						Message: models.Message{
							Role:    "assistant",
							Content: "Second choice response",
						},
					},
				},
			},
			verbose: false,
			expected: []string{
				"First choice response",
			},
			notExpected: []string{
				"Second choice response",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := NewResponseFormatter()
			output := formatter.Format(tt.response, tt.verbose)

			// Check that expected content is present
			for _, expected := range tt.expected {
				if !strings.Contains(output, expected) {
					t.Errorf("Expected output to contain %q, but it didn't.\nActual output:\n%s", expected, output)
				}
			}

			// Check that unwanted content is not present
			for _, notExpected := range tt.notExpected {
				if strings.Contains(output, notExpected) {
					t.Errorf("Expected output to NOT contain %q, but it did.\nActual output:\n%s", notExpected, output)
				}
			}
		})
	}
}

// TestResponseFormatter_FormatError tests error formatting
func TestResponseFormatter_FormatError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected []string
	}{
		{
			name: "authentication error",
			err:  models.ErrInvalidCredentials,
			expected: []string{
				"Authentication Error:",
				"invalid or expired credentials",
				"Check your GitHub Copilot authentication",
			},
		},
		{
			name: "network error",
			err:  models.ErrNetworkFailure,
			expected: []string{
				"Network Error:",
				"network request failed",
				"Check your internet connection",
			},
		},
		{
			name: "rate limit error",
			err:  models.ErrRateLimitExceeded,
			expected: []string{
				"Rate Limit Error:",
				"API rate limit exceeded",
				"Please try again later",
			},
		},
		{
			name: "config not found error",
			err:  models.ErrConfigNotFound,
			expected: []string{
				"Configuration Error:",
				"github copilot configuration not found",
				"~/.config/github-copilot/apps.json",
			},
		},
		{
			name: "generic error",
			err:  errors.New("something went wrong"),
			expected: []string{
				"Error:",
				"something went wrong",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := NewResponseFormatter()
			output := formatter.FormatError(tt.err)

			for _, expected := range tt.expected {
				if !strings.Contains(output, expected) {
					t.Errorf("Expected error output to contain %q, but it didn't.\nActual output:\n%s", expected, output)
				}
			}
		})
	}
}

// TestResponseFormatter_Highlight tests syntax highlighting
func TestResponseFormatter_Highlight(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []string
	}{
		{
			name:    "python code block",
			content: "```python\nprint('hello world')\n```",
			expected: []string{
				"print",
				"hello world",
			},
		},
		{
			name:    "bash code block",
			content: "```bash\nls -la\necho 'done'\n```",
			expected: []string{
				"ls",
				"-la",
				"done",
			},
		},
		{
			name:    "plain code block",
			content: "```\nsome code\nwithout language\n```",
			expected: []string{
				"some code",
				"without language",
			},
		},
		{
			name:    "multiple code blocks",
			content: "First:\n```python\nprint('1')\n```\n\nSecond:\n```go\nfmt.Println('2')\n```",
			expected: []string{
				"First:",
				"print",
				"1",
				"Second:",
				"fmt.Println",
				"2",
			},
		},
		{
			name:    "no code blocks",
			content: "Just plain text without any code",
			expected: []string{
				"Just plain text without any code",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := NewResponseFormatter()
			output := formatter.Highlight(tt.content)

			for _, expected := range tt.expected {
				if !strings.Contains(output, expected) {
					t.Errorf("Expected highlighted output to contain %q, but it didn't.\nActual output:\n%s", expected, output)
				}
			}
		})
	}
}

// TestResponseFormatter_Wrap tests text wrapping
func TestResponseFormatter_Wrap(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		width    int
		expected int // Expected number of lines
	}{
		{
			name:     "short text no wrapping",
			text:     "Short line",
			width:    80,
			expected: 1,
		},
		{
			name:     "long text needs wrapping",
			text:     "This is a very long line that definitely needs to be wrapped because it exceeds the specified width limit",
			width:    20,
			expected: 6, // Should wrap into multiple lines
		},
		{
			name:     "text with newlines",
			text:     "Line 1\nLine 2\nLine 3",
			width:    80,
			expected: 3,
		},
		{
			name:     "empty text",
			text:     "",
			width:    80,
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := NewResponseFormatter()
			output := formatter.Wrap(tt.text, tt.width)

			lines := strings.Split(strings.TrimSpace(output), "\n")
			if tt.expected == 0 && output == "" {
				lines = []string{} // Empty case
			}

			if len(lines) != tt.expected {
				t.Errorf("Expected %d lines, got %d.\nOutput: %q", tt.expected, len(lines), output)
			}
		})
	}
}

// TestResponseFormatter_StripMarkdown tests markdown stripping
func TestResponseFormatter_StripMarkdown(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "bold text",
			input:    "This is **bold** text",
			expected: "This is bold text",
		},
		{
			name:     "italic text",
			input:    "This is *italic* text",
			expected: "This is italic text",
		},
		{
			name:     "inline code",
			input:    "Use `grep` command",
			expected: "Use grep command",
		},
		{
			name:     "headers",
			input:    "# Header 1\n## Header 2",
			expected: "Header 1\nHeader 2",
		},
		{
			name:     "mixed markdown",
			input:    "# Title\n\nThis has **bold** and *italic* and `code`.",
			expected: "Title\n\nThis has bold and italic and code.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			formatter := NewResponseFormatter()
			output := formatter.StripMarkdown(tt.input)

			if output != tt.expected {
				t.Errorf("Expected %q, got %q", tt.expected, output)
			}
		})
	}
}

// TestResponseFormatter_ColorSupport tests color support detection
func TestResponseFormatter_ColorSupport(t *testing.T) {
	formatter := NewResponseFormatter()

	// Should detect color support (implementation dependent)
	hasColor := formatter.SupportsColor()

	// Just verify it returns a boolean without error
	if hasColor {
		t.Log("Color support detected")
	} else {
		t.Log("No color support detected")
	}
}

// TestResponseFormatter_WriteTo tests writing to custom writer
func TestResponseFormatter_WriteTo(t *testing.T) {
	response := &models.CompletionResponse{
		Choices: []models.CompletionChoice{
			{
				Message: models.Message{
					Role:    "assistant",
					Content: "Test response content",
				},
			},
		},
	}

	formatter := NewResponseFormatter()

	// Test writing to buffer
	var buf bytes.Buffer
	err := formatter.WriteTo(&buf, response, false)

	if err != nil {
		t.Errorf("WriteTo failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "Test response content") {
		t.Errorf("Expected output to contain response content, got: %q", output)
	}
}

// Benchmark tests

// BenchmarkResponseFormatter_Format benchmarks response formatting
func BenchmarkResponseFormatter_Format(b *testing.B) {
	response := &models.CompletionResponse{
		Choices: []models.CompletionChoice{
			{
				Message: models.Message{
					Role:    "assistant",
					Content: "```python\nfor i in range(10):\n    print(i)\n```\n\nThis code prints numbers 0 to 9.",
				},
				FinishReason: "stop",
			},
		},
		Usage: models.CompletionUsage{
			PromptTokens:     5,
			CompletionTokens: 20,
			TotalTokens:      25,
		},
	}

	formatter := NewResponseFormatter()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = formatter.Format(response, false)
	}
}

// BenchmarkResponseFormatter_Highlight benchmarks syntax highlighting
func BenchmarkResponseFormatter_Highlight(b *testing.B) {
	content := "```python\ndef fibonacci(n):\n    if n <= 1:\n        return n\n    return fibonacci(n-1) + fibonacci(n-2)\n```"

	formatter := NewResponseFormatter()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = formatter.Highlight(content)
	}
}

// TestResponseFormatter_GlowIntegration tests glow-specific functionality
func TestResponseFormatter_GlowIntegration(t *testing.T) {
	formatter := NewResponseFormatter().(*responseFormatter)

	// Test glow detection
	t.Run("glow detection", func(t *testing.T) {
		hasGlow := formatter.hasGlowInstalled()
		t.Logf("Glow detected: %v", hasGlow)

		// Test caching behavior
		hasGlow2 := formatter.hasGlowInstalled()
		if hasGlow != hasGlow2 {
			t.Error("Glow detection should be cached and return consistent results")
		}
	})

	// Test glow rendering (only if glow is available)
	if formatter.hasGlowInstalled() {
		t.Run("glow rendering", func(t *testing.T) {
			content := "# Test Header\n\n```python\nprint('hello')\n```\n\nSome text"
			output, err := formatter.renderWithGlow(content)
			if err != nil {
				t.Errorf("Glow rendering failed: %v", err)
			}

			// Verify content is transformed
			if !strings.Contains(output, "print") {
				t.Error("Glow output should contain code content")
			}

			// Verify glow adds formatting/coloring (output should be different from input)
			if output == content {
				t.Error("Glow should transform the input content")
			}
		})

		t.Run("glow fallback on error", func(t *testing.T) {
			// Test that malformed content still gets processed
			content := "```\nprint('test')\n```"
			output := formatter.Highlight(content)

			// Should contain the code content regardless
			if !strings.Contains(output, "print") {
				t.Error("Output should contain code content even if glow has issues")
			}
		})
	} else {
		t.Log("Skipping glow-specific tests - glow not available")
	}
}

// TestResponseFormatter_BuiltinHighlighting tests that built-in highlighting still works
func TestResponseFormatter_BuiltinHighlighting(t *testing.T) {
	formatter := NewResponseFormatter().(*responseFormatter)

	// Force disable glow for this test
	originalHasGlow := formatter.hasGlow
	falseValue := false
	formatter.hasGlow = &falseValue
	defer func() { formatter.hasGlow = originalHasGlow }()

	content := "```python\nprint('hello world')\n```"
	output := formatter.Highlight(content)

	// With built-in highlighting, we should see language markers
	expectedBuiltinMarkers := []string{
		"python",      // Language identifier
		"print",       // Code content
		"hello world", // String content
	}

	for _, expected := range expectedBuiltinMarkers {
		if !strings.Contains(output, expected) {
			t.Errorf("Built-in highlighting should contain %q, but it didn't.\nActual output:\n%s", expected, output)
		}
	}
}
