// Package formatter provides response formatting and terminal output functionality
// for the GitHub Copilot CLI tool.
//
// This package handles:
// - Formatting AI completion responses for terminal display
// - Syntax highlighting for code blocks
// - Error message formatting with helpful guidance
// - Text wrapping and markdown processing
// - Color support detection and terminal adaptation
//
// Example usage:
//
//	formatter := formatter.NewResponseFormatter()
//	output := formatter.Format(response, verbose)
//	fmt.Print(output)
//
//	// Or write to custom writer
//	err := formatter.WriteTo(os.Stdout, response, verbose)
//
// The package follows these design principles:
// - Clean and readable terminal output
// - Syntax highlighting for better code readability
// - Responsive formatting based on terminal capabilities
// - Helpful error messages with actionable guidance
// - Configurable verbosity levels
//
// Future AI enhancements could include:
// - Smart code block detection and highlighting
// - Dynamic terminal width detection and responsive formatting
// - Theme support for different color schemes
// - Interactive output with clickable links and references
// - Integration with external pagers for long responses
package formatter

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/user/copilot-cli/internal/models"
)

// ResponseFormatter handles formatting of API responses and errors for terminal display.
//
// The formatter provides:
// - Clean formatting of completion responses
// - Syntax highlighting for code blocks
// - Contextual error messages with helpful guidance
// - Text wrapping and markdown processing
// - Support for both verbose and concise output modes
//
// All methods are stateless and can be called concurrently.
//
// Future enhancements:
// - Configurable color themes and styles
// - Plugin system for custom formatters
// - Rich text formatting with interactive elements
// - Integration with terminal multiplexers
// - Support for streaming response formatting
type ResponseFormatter interface {
	// Format processes a completion response and returns formatted text.
	// Handles code highlighting, text wrapping, and verbose information.
	//
	// Parameters:
	// - response: API completion response to format
	// - verbose: include additional information like token usage
	//
	// Returns:
	// - string: formatted response ready for terminal display
	Format(response *models.CompletionResponse, verbose bool) string

	// FormatError processes an error and returns user-friendly error message.
	// Provides contextual information and actionable guidance.
	//
	// Parameters:
	// - err: error to format
	//
	// Returns:
	// - string: formatted error message
	FormatError(err error) string

	// Highlight applies syntax highlighting to text content.
	// Detects code blocks and applies appropriate formatting.
	//
	// Parameters:
	// - content: text content with potential code blocks
	//
	// Returns:
	// - string: content with syntax highlighting applied
	Highlight(content string) string

	// Wrap performs intelligent text wrapping at specified width.
	// Preserves code blocks and handles indentation properly.
	//
	// Parameters:
	// - text: text to wrap
	// - width: maximum line width
	//
	// Returns:
	// - string: wrapped text
	Wrap(text string, width int) string

	// StripMarkdown removes markdown formatting from text.
	// Useful for plain text output or when colors aren't supported.
	//
	// Parameters:
	// - text: markdown-formatted text
	//
	// Returns:
	// - string: plain text without markdown formatting
	StripMarkdown(text string) string

	// SupportsColor detects if the current terminal supports color output.
	// Used to conditionally apply syntax highlighting and colors.
	//
	// Returns:
	// - bool: true if terminal supports colors
	SupportsColor() bool

	// WriteTo writes formatted response directly to an io.Writer.
	// Useful for streaming output or custom writers.
	//
	// Parameters:
	// - writer: destination for formatted output
	// - response: API completion response to format
	// - verbose: include additional information
	//
	// Returns:
	// - error: writing errors
	WriteTo(writer io.Writer, response *models.CompletionResponse, verbose bool) error
}

// responseFormatter implements the ResponseFormatter interface
type responseFormatter struct {
	// supportsColor caches color support detection result
	supportsColor *bool

	// terminalWidth is the detected terminal width (default 80)
	terminalWidth int

	// hasGlow caches glow availability detection result
	hasGlow *bool
}

// NewResponseFormatter creates a new response formatter instance.
//
// Returns:
// - ResponseFormatter: configured formatter ready for use
//
// The formatter automatically detects terminal capabilities and
// configures appropriate formatting options.
//
// Future enhancements:
// - Configuration options for custom formatting
// - Theme loading from configuration files
// - Dynamic capability detection
func NewResponseFormatter() ResponseFormatter {
	return &responseFormatter{
		terminalWidth: 80, // Default width
	}
}

// Format processes a completion response and returns formatted text.
func (f *responseFormatter) Format(response *models.CompletionResponse, verbose bool) string {
	if response == nil || len(response.Choices) == 0 {
		return "No response received from GitHub Copilot.\n"
	}

	var output strings.Builder

	// Get the first choice (primary response)
	choice := response.Choices[0]
	content := choice.Message.Content

	// Apply syntax highlighting if supported
	if f.SupportsColor() {
		content = f.Highlight(content)
	}

	// Wrap content to terminal width
	content = f.Wrap(content, f.terminalWidth)

	// Write main content
	output.WriteString(content)
	output.WriteString("\n")

	// Add verbose information if requested
	if verbose {
		output.WriteString("\n")
		f.writeVerboseInfo(&output, response)
	}

	return output.String()
}

// FormatError processes an error and returns user-friendly error message.
func (f *responseFormatter) FormatError(err error) string {
	if err == nil {
		return ""
	}

	var output strings.Builder

	// Determine error type and provide contextual guidance
	switch err {
	case models.ErrInvalidCredentials:
		output.WriteString("🔒 Authentication Error:\n")
		output.WriteString("  " + err.Error() + "\n\n")
		output.WriteString("💡 To fix this:\n")
		output.WriteString("  1. Check your GitHub Copilot authentication\n")
		output.WriteString("  2. Ensure you have an active Copilot subscription\n")
		output.WriteString("  3. Try running: gh auth login\n")

	case models.ErrConfigNotFound:
		output.WriteString("📁 Configuration Error:\n")
		output.WriteString("  " + err.Error() + "\n\n")
		output.WriteString("💡 To fix this:\n")
		output.WriteString("  1. Make sure GitHub Copilot is installed and authenticated\n")
		output.WriteString("  2. Check that ~/.config/github-copilot/apps.json exists\n")
		output.WriteString("  3. Try logging in to GitHub Copilot again\n")

	case models.ErrNetworkFailure:
		output.WriteString("🌐 Network Error:\n")
		output.WriteString("  " + err.Error() + "\n\n")
		output.WriteString("💡 To fix this:\n")
		output.WriteString("  1. Check your internet connection\n")
		output.WriteString("  2. Verify GitHub API accessibility\n")
		output.WriteString("  3. Try again in a few moments\n")

	case models.ErrRateLimitExceeded:
		output.WriteString("⏱️  Rate Limit Error:\n")
		output.WriteString("  " + err.Error() + "\n\n")
		output.WriteString("💡 To fix this:\n")
		output.WriteString("  1. Please try again later\n")
		output.WriteString("  2. Consider upgrading your Copilot plan for higher limits\n")

	case models.ErrEmptyQuery:
		output.WriteString("❓ Query Error:\n")
		output.WriteString("  " + err.Error() + "\n\n")
		output.WriteString("💡 Usage:\n")
		output.WriteString("  copilot-cli \"your programming question here\"\n")

	default:
		output.WriteString("❌ Error:\n")
		output.WriteString("  " + err.Error() + "\n")
	}

	return output.String()
}

// Highlight applies syntax highlighting to text content.
func (f *responseFormatter) Highlight(content string) string {
	if !f.SupportsColor() {
		return content
	}

	// Try using glow first if available (for layout improvements)
	if f.hasGlowInstalled() {
		if glowOutput, err := f.renderWithGlow(content); err == nil {
			// Even if glow doesn't add colors, it might improve layout
			// Then we'll add our own colors to the formatted content
			return f.addColorsToText(glowOutput)
		}
		// If glow fails, fall back to built-in highlighting
	}

	// Fallback to built-in syntax highlighting
	return f.highlightBuiltin(content)
}

// addColorsToText adds color highlighting to already formatted text
func (f *responseFormatter) addColorsToText(text string) string {
	if !f.SupportsColor() {
		return text
	}

	lines := strings.Split(text, "\n")
	for i, line := range lines {
		// Color code-like lines (lines with indentation that look like code)
		trimmed := strings.TrimSpace(line)
		if len(line) > len(trimmed) && len(trimmed) > 0 {
			// This looks like indented code
			lines[i] = f.colorizeCodeLine(line)
		} else {
			// This might be regular text, apply basic markdown-style coloring
			lines[i] = f.colorizeTextLine(line)
		}
	}

	return strings.Join(lines, "\n")
}

// colorizeCodeLine applies syntax highlighting to a code line
func (f *responseFormatter) colorizeCodeLine(line string) string {
	// Preserve indentation
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	code := strings.TrimSpace(line)

	// Apply basic syntax highlighting patterns
	code = f.highlightBasicSyntax(code)

	// Return with preserved indentation (no background color)
	return indent + code
}

// colorizeTextLine applies basic markdown-style coloring to text
func (f *responseFormatter) colorizeTextLine(line string) string {
	// Headers
	if strings.HasPrefix(strings.TrimSpace(line), "#") {
		return "\033[1;36m" + line + "\033[0m" // Bright cyan for headers
	}

	// Bold text patterns **text**
	boldRegex := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	line = boldRegex.ReplaceAllString(line, "\033[1m$1\033[0m")

	// Inline code `code`
	inlineCodeRegex := regexp.MustCompile("`([^`]+)`")
	line = inlineCodeRegex.ReplaceAllString(line, "\033[48;5;240m\033[37m$1\033[0m")

	return line
}

// highlightBasicSyntax applies language-agnostic syntax highlighting
func (f *responseFormatter) highlightBasicSyntax(code string) string {
	// Keywords (common across many languages)
	keywords := []string{
		"def", "class", "import", "from", "if", "else", "elif", "for", "while", "return", "try", "except",
		"func", "package", "var", "const", "type", "interface",
		"function", "let", "const", "var", "async", "await",
		"echo", "ls", "cd", "mkdir", "rm", "cp", "mv", "grep", "sed", "awk",
	}

	for _, keyword := range keywords {
		pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(keyword) + `\b`)
		code = pattern.ReplaceAllString(code, "\033[94m"+keyword+"\033[0m") // Blue for keywords
	}

	// String highlighting
	stringRegex1 := regexp.MustCompile(`"([^"]*)"`)
	code = stringRegex1.ReplaceAllString(code, "\033[92m\"$1\"\033[0m") // Green for strings

	stringRegex2 := regexp.MustCompile(`'([^']*)'`)
	code = stringRegex2.ReplaceAllString(code, "\033[92m'$1'\033[0m") // Green for strings

	// Comments
	commentRegex := regexp.MustCompile(`(#[^\n]*)`)
	code = commentRegex.ReplaceAllString(code, "\033[90m$1\033[0m") // Gray for comments

	// Numbers
	numberRegex := regexp.MustCompile(`\b(\d+\.?\d*)\b`)
	code = numberRegex.ReplaceAllString(code, "\033[93m$1\033[0m") // Yellow for numbers

	return code
}

// highlightBuiltin applies the original built-in syntax highlighting
func (f *responseFormatter) highlightBuiltin(content string) string {
	// Regular expressions for code block detection
	codeBlockRegex := regexp.MustCompile("```([a-z]*)\n([\\s\\S]*?)\n```")
	inlineCodeRegex := regexp.MustCompile("`([^`]+)`")

	// Highlight code blocks
	content = codeBlockRegex.ReplaceAllStringFunc(content, func(match string) string {
		submatches := codeBlockRegex.FindStringSubmatch(match)
		if len(submatches) < 3 {
			return match
		}

		language := submatches[1]
		code := submatches[2]

		// Apply basic color formatting
		highlighted := f.highlightCode(code, language)

		// Format with color and borders
		result := fmt.Sprintf("\033[90m┌─ %s\033[0m\n", language)
		for _, line := range strings.Split(highlighted, "\n") {
			result += fmt.Sprintf("\033[90m│\033[0m %s\n", line)
		}
		result += "\033[90m└─\033[0m"

		return result
	})

	// Highlight inline code
	content = inlineCodeRegex.ReplaceAllString(content, "\033[36m$1\033[0m")

	return content
}

// Wrap performs intelligent text wrapping at specified width.
func (f *responseFormatter) Wrap(text string, width int) string {
	if width <= 0 || len(text) == 0 {
		return text
	}

	var result strings.Builder
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}

		// Don't wrap lines that are part of code blocks or have special formatting
		if f.isSpecialLine(line) {
			result.WriteString(line)
			continue
		}

		// Wrap regular text lines
		wrapped := f.wrapLine(line, width)
		result.WriteString(wrapped)
	}

	return result.String()
}

// StripMarkdown removes markdown formatting from text.
func (f *responseFormatter) StripMarkdown(text string) string {
	// Remove code blocks
	codeBlockRegex := regexp.MustCompile("```[a-z]*\n([\\s\\S]*?)\n```")
	text = codeBlockRegex.ReplaceAllString(text, "$1")

	// Remove inline code
	inlineCodeRegex := regexp.MustCompile("`([^`]+)`")
	text = inlineCodeRegex.ReplaceAllString(text, "$1")

	// Remove bold
	boldRegex := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	text = boldRegex.ReplaceAllString(text, "$1")

	// Remove italic
	italicRegex := regexp.MustCompile(`\*([^*]+)\*`)
	text = italicRegex.ReplaceAllString(text, "$1")

	// Remove headers
	headerRegex := regexp.MustCompile(`^#{1,6}\s*(.*)$`)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = headerRegex.ReplaceAllString(line, "$1")
	}
	text = strings.Join(lines, "\n")

	return text
}

// SupportsColor detects if the current terminal supports color output.
func (f *responseFormatter) SupportsColor() bool {
	if f.supportsColor != nil {
		return *f.supportsColor
	}

	// Check for color support indicators
	term := os.Getenv("TERM")
	colorterm := os.Getenv("COLORTERM")

	hasColor := (term != "" && term != "dumb") ||
		colorterm != "" ||
		os.Getenv("FORCE_COLOR") != ""

	f.supportsColor = &hasColor
	return hasColor
}

// WriteTo writes formatted response directly to an io.Writer.
func (f *responseFormatter) WriteTo(writer io.Writer, response *models.CompletionResponse, verbose bool) error {
	formatted := f.Format(response, verbose)
	_, err := writer.Write([]byte(formatted))
	return err
}

// hasGlowInstalled detects if glow is available in the system PATH.
func (f *responseFormatter) hasGlowInstalled() bool {
	if f.hasGlow != nil {
		return *f.hasGlow
	}

	// Check if glow command is available
	_, err := exec.LookPath("glow")
	hasGlow := err == nil

	f.hasGlow = &hasGlow
	return hasGlow
}

// renderWithGlow renders markdown content using the glow CLI tool.
func (f *responseFormatter) renderWithGlow(content string) (string, error) {
	if !f.hasGlowInstalled() {
		return content, fmt.Errorf("glow not available")
	}

	// Create glow command with no styling to get pure layout
	args := []string{"-", "--style=notty", "--width=80"}
	cmd := exec.Command("glow", args...)
	cmd.Stdin = strings.NewReader(content)

	// Capture output
	output, err := cmd.Output()
	if err != nil {
		return content, err
	}

	result := string(output)

	// Only add our colors if terminal supports them
	if f.SupportsColor() {
		result = f.addColorsToPlainGlowOutput(result)
	}

	return strings.TrimSuffix(result, "\n"), nil
}

// addColorsToPlainGlowOutput adds colors to plain glow output
func (f *responseFormatter) addColorsToPlainGlowOutput(content string) string {
	lines := strings.Split(content, "\n")
	var result strings.Builder

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Handle headers (lines starting with #)
		if strings.HasPrefix(trimmed, "#") {
			result.WriteString("\033[96m" + line + "\033[0m")
		} else if strings.HasPrefix(line, "    ") && len(trimmed) > 0 {
			// Handle indented code lines
			codeContent := strings.TrimPrefix(line, "    ")
			highlighted := f.addSyntaxColors(codeContent)
			result.WriteString("    " + highlighted)
		} else {
			// Handle regular text lines
			processed := line

			// Bold text
			boldRegex := regexp.MustCompile(`\*\*([^*]+)\*\*`)
			processed = boldRegex.ReplaceAllString(processed, "\033[1m$1\033[0m")

			// Bullet points
			if strings.Contains(processed, "•") {
				processed = strings.ReplaceAll(processed, "•", "\033[36m•\033[0m")
			}

			result.WriteString(processed)
		}

		if i < len(lines)-1 {
			result.WriteString("\n")
		}
	}

	return result.String()
}

// addSyntaxColors adds syntax highlighting to a single line of code
func (f *responseFormatter) addSyntaxColors(line string) string {
	// Skip if already colored to avoid double processing
	if strings.Contains(line, "\033[") {
		return line
	}

	// Keywords - blue
	keywords := []string{"def", "class", "import", "from", "if", "else", "elif", "for", "while", "return", "try", "except", "func", "package", "var", "const", "type", "function", "let", "echo"}
	for _, keyword := range keywords {
		pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(keyword) + `\b`)
		line = pattern.ReplaceAllString(line, "\033[94m"+keyword+"\033[0m")
	}

	// Strings - green
	stringRegex := regexp.MustCompile(`"([^"]*)"`)
	line = stringRegex.ReplaceAllString(line, "\033[92m\"$1\"\033[0m")

	stringRegex2 := regexp.MustCompile(`'([^']*)'`)
	line = stringRegex2.ReplaceAllString(line, "\033[92m'$1'\033[0m")

	// Comments - gray
	commentRegex := regexp.MustCompile(`(#.*)$`)
	line = commentRegex.ReplaceAllString(line, "\033[90m$1\033[0m")

	return line
}

// addSyntaxHighlightingToGlowOutput adds color highlighting to code in glow's output
func (f *responseFormatter) addSyntaxHighlightingToGlowOutput(content string) string {
	// Clean up any existing color codes first
	content = f.cleanAllColorCodes(content)

	lines := strings.Split(content, "\n")
	var result strings.Builder
	inCodeBlock := false

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		isIndented := strings.HasPrefix(line, "    ") && len(trimmed) > 0

		if isIndented {
			if !inCodeBlock {
				inCodeBlock = true
			}
			// Apply syntax highlighting to code (clean version)
			highlighted := f.highlightCodeLineClean(strings.TrimPrefix(line, "    "))
			result.WriteString("    " + highlighted)
		} else {
			if inCodeBlock {
				inCodeBlock = false
			}
			// Apply clean markdown highlighting
			highlighted := f.addCleanMarkdownColors(line)
			result.WriteString(highlighted)
		}

		if i < len(lines)-1 {
			result.WriteString("\n")
		}
	}

	return result.String()
}

// cleanAllColorCodes removes all ANSI color codes from content
func (f *responseFormatter) cleanAllColorCodes(content string) string {
	// Remove all ANSI escape sequences
	ansiRegex := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	content = ansiRegex.ReplaceAllString(content, "")

	// Also clean up any literal color codes that might have been displayed
	literalRegex := regexp.MustCompile(`\[[0-9;]+m`)
	content = literalRegex.ReplaceAllString(content, "")

	return content
}

// highlightCodeLineClean applies clean syntax highlighting without backgrounds
func (f *responseFormatter) highlightCodeLineClean(line string) string {
	// Keywords - blue
	keywords := []string{"def", "class", "import", "from", "if", "else", "elif", "for", "while", "return", "try", "except", "func", "package", "var", "const", "type", "function", "let", "echo"}
	for _, keyword := range keywords {
		pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(keyword) + `\b`)
		line = pattern.ReplaceAllString(line, "\033[94m"+keyword+"\033[0m")
	}

	// Strings - green
	stringRegex := regexp.MustCompile(`"([^"]*)"`)
	line = stringRegex.ReplaceAllString(line, "\033[92m\"$1\"\033[0m")

	stringRegex2 := regexp.MustCompile(`'([^']*)'`)
	line = stringRegex2.ReplaceAllString(line, "\033[92m'$1'\033[0m")

	// Comments - gray
	commentRegex := regexp.MustCompile(`(#.*)$`)
	line = commentRegex.ReplaceAllString(line, "\033[90m$1\033[0m")

	return line
}

// addCleanMarkdownColors adds clean colors to markdown elements
func (f *responseFormatter) addCleanMarkdownColors(line string) string {
	// Headers - cyan
	if strings.HasPrefix(strings.TrimSpace(line), "#") {
		headerRegex := regexp.MustCompile(`^(\s*)(#+\s*.*)$`)
		line = headerRegex.ReplaceAllString(line, "$1\033[96m$2\033[0m")
	}

	// Bold text - keep glow's formatting but don't double-process
	boldRegex := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	line = boldRegex.ReplaceAllString(line, "\033[1m$1\033[0m")

	// Bullet points - cyan
	if strings.Contains(line, "•") {
		line = strings.ReplaceAll(line, "•", "\033[36m•\033[0m")
	}

	return line
}

// cleanBackgroundColors removes background color ANSI codes while preserving foreground colors
func (f *responseFormatter) cleanBackgroundColors(content string) string {
	// Remove background color codes like [48;5;236m
	backgroundRegex := regexp.MustCompile(`\x1b\[48;[0-9;]*m`)
	content = backgroundRegex.ReplaceAllString(content, "")

	// Remove standard background colors [40-47m
	backgroundRegex2 := regexp.MustCompile(`\x1b\[[4][0-7]m`)
	content = backgroundRegex2.ReplaceAllString(content, "")

	// Remove 256-color background patterns like [48;5;NNNm
	backgroundRegex3 := regexp.MustCompile(`\x1b\[48;5;\d+m`)
	content = backgroundRegex3.ReplaceAllString(content, "")

	// Also handle the literal format without escape sequence
	backgroundRegex4 := regexp.MustCompile(`\[48;5;\d+m`)
	content = backgroundRegex4.ReplaceAllString(content, "")

	return content
}

// highlightCodeLine applies syntax highlighting to a single line of code
func (f *responseFormatter) highlightCodeLine(line string) string {
	// Apply basic keyword highlighting
	for language, keywords := range map[string][]string{
		"": {"def", "class", "import", "from", "if", "else", "elif", "for", "while", "return", "try", "except", "func", "package", "var", "const", "type", "function", "let", "const"},
	} {
		_ = language
		for _, keyword := range keywords {
			pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(keyword) + `\b`)
			line = pattern.ReplaceAllString(line, "\033[94m"+keyword+"\033[0m")
		}
	}

	// Highlight strings
	stringRegex := regexp.MustCompile(`"([^"]*)"`)
	line = stringRegex.ReplaceAllString(line, "\033[92m\"$1\"\033[0m")

	stringRegex2 := regexp.MustCompile(`'([^']*)'`)
	line = stringRegex2.ReplaceAllString(line, "\033[92m'$1'\033[0m")

	// Highlight comments
	commentRegex := regexp.MustCompile(`(#.*)$`)
	line = commentRegex.ReplaceAllString(line, "\033[90m$1\033[0m")

	return line
}

// addBasicMarkdownColors adds subtle colors to markdown elements in glow output
func (f *responseFormatter) addBasicMarkdownColors(line string) string {
	// Don't add background colors - that was the issue!
	// Just add foreground colors for text elements

	// Highlight bold text markers that glow might preserve
	boldRegex := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	line = boldRegex.ReplaceAllString(line, "\033[1m$1\033[0m")

	// Add subtle color to bullet points
	if strings.Contains(line, "•") {
		line = strings.ReplaceAll(line, "•", "\033[36m•\033[0m")
	}

	// Highlight headers with color (no background)
	if strings.HasPrefix(strings.TrimSpace(line), "#") {
		headerRegex := regexp.MustCompile(`^(\s*)(#+)(.*)$`)
		line = headerRegex.ReplaceAllString(line, "$1\033[96m$2$3\033[0m")
	}

	return line
}

// Helper methods

// writeVerboseInfo adds verbose information to output
func (f *responseFormatter) writeVerboseInfo(output *strings.Builder, response *models.CompletionResponse) {
	output.WriteString("─────────────────────────────────────────────────\n")

	// Token usage information
	if response.Usage.TotalTokens > 0 {
		output.WriteString(fmt.Sprintf("📊 Token usage: %d prompt + %d completion = %d total\n",
			response.Usage.PromptTokens,
			response.Usage.CompletionTokens,
			response.Usage.TotalTokens))
	}

	// Model information
	if response.Model != "" {
		output.WriteString(fmt.Sprintf("🤖 Model: %s\n", response.Model))
	}

	// Finish reason
	if len(response.Choices) > 0 && response.Choices[0].FinishReason != "" {
		output.WriteString(fmt.Sprintf("✅ Completion reason: %s\n", response.Choices[0].FinishReason))
	}
}

// highlightCode applies basic syntax highlighting to code
func (f *responseFormatter) highlightCode(code, language string) string {
	// Simple keyword highlighting for common languages
	keywords := map[string][]string{
		"python":     {"def", "class", "import", "from", "if", "else", "elif", "for", "while", "return", "try", "except"},
		"go":         {"func", "package", "import", "if", "else", "for", "range", "return", "var", "const", "type"},
		"javascript": {"function", "const", "let", "var", "if", "else", "for", "while", "return", "class"},
		"bash":       {"echo", "ls", "cd", "mkdir", "rm", "cp", "mv", "grep", "sed", "awk"},
	}

	if keywordList, exists := keywords[language]; exists {
		for _, keyword := range keywordList {
			pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(keyword) + `\b`)
			code = pattern.ReplaceAllString(code, "\033[94m"+keyword+"\033[0m")
		}
	}

	// Highlight strings
	stringRegex := regexp.MustCompile(`"([^"]*)"`)
	code = stringRegex.ReplaceAllString(code, "\033[92m\"$1\"\033[0m")

	stringRegex2 := regexp.MustCompile(`'([^']*)'`)
	code = stringRegex2.ReplaceAllString(code, "\033[92m'$1'\033[0m")

	// Highlight comments
	if language == "python" || language == "bash" {
		commentRegex := regexp.MustCompile(`#(.*)$`)
		code = commentRegex.ReplaceAllString(code, "\033[90m#$1\033[0m")
	}

	return code
}

// isSpecialLine checks if a line should not be wrapped (code, etc.)
func (f *responseFormatter) isSpecialLine(line string) bool {
	// Don't wrap lines that start with code indicators
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "│") ||
		strings.HasPrefix(trimmed, "┌─") ||
		strings.HasPrefix(trimmed, "└─") ||
		strings.HasPrefix(trimmed, "```") ||
		strings.HasPrefix(line, "    ") // Indented code
}

// wrapLine wraps a single line to specified width
func (f *responseFormatter) wrapLine(line string, width int) string {
	if len(line) <= width {
		return line
	}

	var result strings.Builder
	words := strings.Fields(line)
	currentLineLength := 0

	for i, word := range words {
		// If adding this word would exceed width, start new line
		if currentLineLength+len(word)+1 > width && currentLineLength > 0 {
			result.WriteString("\n")
			result.WriteString(word)
			currentLineLength = len(word)
		} else {
			if i > 0 {
				result.WriteString(" ")
				currentLineLength++
			}
			result.WriteString(word)
			currentLineLength += len(word)
		}
	}

	return result.String()
}
