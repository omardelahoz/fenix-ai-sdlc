package kernel

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

// CLIBridgeAdapter implements contracts.AIProvider by invoking an official
// subscription-authenticated CLI subprocess (e.g., codex, claude, gemini)
// and piping the normalized prompt over stdin (ADR-0018).
type CLIBridgeAdapter struct {
	config contracts.CLIBridgeConfig
}

// NewCLIBridgeAdapter creates a CLIBridgeAdapter from a CLIBridgeConfig.
func NewCLIBridgeAdapter(cfg *contracts.CLIBridgeConfig) *CLIBridgeAdapter {
	c := *cfg
	if c.Name == "" {
		c.Name = "custom-cli"
	}
	if c.Timeout <= 0 {
		c.Timeout = 180
	}
	return &CLIBridgeAdapter{config: c}
}

// NewCodexCLIAdapter returns a preset CLIBridgeAdapter for OpenAI Codex CLI (ChatGPT Plus/Pro subscription).
func NewCodexCLIAdapter(model string) *CLIBridgeAdapter {
	return NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:      "codex-cli",
		Binary:    "codex",
		Args:      []string{"exec", "-"},
		Model:     model,
		ModelFlag: "--model",
		Timeout:   180,
		LoginHint: "codex login",
	})
}

// NewClaudeCLIAdapter returns a preset CLIBridgeAdapter for Claude Code CLI (Claude Pro/Max subscription).
func NewClaudeCLIAdapter(model string) *CLIBridgeAdapter {
	return NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:      "claude-cli",
		Binary:    "claude",
		Args:      []string{"-p"},
		Model:     model,
		ModelFlag: "--model",
		Timeout:   180,
		LoginHint: "claude login",
	})
}

// NewGeminiCLIAdapter returns a preset CLIBridgeAdapter for Gemini CLI (Google account / Workspace subscription).
func NewGeminiCLIAdapter(model string) *CLIBridgeAdapter {
	return NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:      "gemini-cli",
		Binary:    "gemini",
		Args:      []string{"-p", ""},
		Model:     model,
		ModelFlag: "-m",
		Timeout:   180,
		LoginHint: "gemini",
	})
}

// NewAntigravityCLIAdapter returns a preset CLIBridgeAdapter for Google Antigravity CLI (agy).
func NewAntigravityCLIAdapter(model string) *CLIBridgeAdapter {
	return NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:       "antigravity-cli",
		Binary:     "agy",
		Args:       []string{"--disable-slash-commands", "--output-format", "text"},
		PromptFlag: "--print",
		Model:      model,
		ModelFlag:  "--model",
		Timeout:    180,
		LoginHint:  "agy login",
	})
}

func (a *CLIBridgeAdapter) ProviderName() string { return a.config.Name }

func (a *CLIBridgeAdapter) AvailableModels() []string {
	if a.config.Model != "" {
		return []string{a.config.Model}
	}
	return []string{"subscription-default"}
}

// Chat executes the configured CLI binary, sends the prompt via stdin, and returns stdout.
func (a *CLIBridgeAdapter) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	if a.config.Binary == "" {
		return contracts.Response{}, fmt.Errorf("%s: binary path is not configured", a.config.Name)
	}

	execCtx, cancel := context.WithTimeout(ctx, time.Duration(a.config.Timeout)*time.Second)
	defer cancel()

	promptPayload := formatCLIPrompt(prompt)
	cmd, cleanup := a.buildCommand(execCtx, promptPayload)
	defer cleanup()
	if a.config.PromptFlag == "" {
		cmd.Stdin = strings.NewReader(promptPayload)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errText := strings.TrimSpace(stderr.String())
		if errText == "" {
			errText = err.Error()
		}
		if a.config.LoginHint != "" {
			return contracts.Response{}, fmt.Errorf("%s execution failed: %s (if not authenticated, run: %s)", a.config.Name, errText, a.config.LoginHint)
		}
		return contracts.Response{}, fmt.Errorf("%s execution failed: %s", a.config.Name, errText)
	}

	text := strings.TrimSpace(stdout.String())
	model := a.config.Model
	if model == "" {
		model = a.config.Name + ":default"
	}

	return contracts.Response{
		Text:         text,
		FinishReason: "stop",
		TokenCount:   (len(promptPayload) + len(text)) / 4,
		Model:        model,
		Metadata: map[string]interface{}{
			"transport": "subscription-cli",
			"binary":    a.config.Binary,
		},
	}, nil
}

// Stream executes the configured CLI binary and streams stdout lines as they arrive.
func (a *CLIBridgeAdapter) Stream(ctx context.Context, prompt contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 100)
	if a.config.Binary == "" {
		close(ch)
		return ch, fmt.Errorf("%s: binary path is not configured", a.config.Name)
	}

	execCtx, cancel := context.WithTimeout(ctx, time.Duration(a.config.Timeout)*time.Second)
	promptPayload := formatCLIPrompt(prompt)
	cmd, cleanup := a.buildCommand(execCtx, promptPayload)
	if a.config.PromptFlag == "" {
		cmd.Stdin = strings.NewReader(promptPayload)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		cleanup()
		cancel()
		close(ch)
		return ch, fmt.Errorf("%s failed to attach stdout pipe: %w", a.config.Name, err)
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		cleanup()
		cancel()
		close(ch)
		return ch, fmt.Errorf("%s failed to start %q: %w", a.config.Name, a.config.Binary, err)
	}

	go func() {
		defer close(ch)
		defer cancel()
		defer cleanup()

		scanner := bufio.NewScanner(stdoutPipe)
		for scanner.Scan() {
			ch <- scanner.Text() + "\n"
		}
		if waitErr := cmd.Wait(); waitErr != nil {
			errText := strings.TrimSpace(stderr.String())
			if errText != "" {
				ch <- fmt.Sprintf("Error: %s", errText)
			}
		}
	}()

	return ch, nil
}

func (a *CLIBridgeAdapter) buildCommand(ctx context.Context, promptPayload string) (*exec.Cmd, func()) {
	cleanup := func() {}
	args := append([]string(nil), a.config.Args...)
	if a.config.Model != "" && a.config.ModelFlag != "" {
		args = append([]string{a.config.ModelFlag, a.config.Model}, args...)
	}
	if a.config.PromptFlag != "" {
		argPayload := promptPayload
		// Windows CreateProcessW enforces a ~32KB command-line length limit.
		// Spill large prompts (e.g., complex FDL EngineeringIR JSON) to a temp file.
		if len(promptPayload) > 12000 {
			if tmpFile, err := os.CreateTemp("", "fenix-prompt-*.txt"); err == nil {
				_, _ = tmpFile.WriteString(promptPayload)
				_ = tmpFile.Close()
				tmpPath := tmpFile.Name()
				cleanup = func() { _ = os.Remove(tmpPath) }
				argPayload = fmt.Sprintf("Read the complete system instructions and EngineeringIR specification from %s and return the requested output directly.", tmpPath)
			}
		}
		args = append(args, a.config.PromptFlag, argPayload)
	}

	cmd := exec.CommandContext(ctx, a.config.Binary, args...)
	if a.config.WorkDir != "" {
		cmd.Dir = a.config.WorkDir
	}
	if len(a.config.Env) > 0 {
		cmd.Env = append([]string(nil), os.Environ()...)
		for k, v := range a.config.Env {
			cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
		}
	}
	return cmd, cleanup
}

func formatCLIPrompt(prompt contracts.Prompt) string {
	var b strings.Builder
	if prompt.SystemMessage != "" {
		b.WriteString("### System Instructions\n")
		b.WriteString(strings.TrimSpace(prompt.SystemMessage))
		b.WriteString("\n\n")
	}
	for _, msg := range prompt.Messages {
		fmt.Fprintf(&b, "### %s\n%s\n\n", msg.Role, msg.Content)
	}
	if prompt.UserMessage != "" {
		duplicate := len(prompt.Messages) > 0 && strings.TrimSpace(prompt.Messages[len(prompt.Messages)-1].Content) == strings.TrimSpace(prompt.UserMessage)
		if !duplicate {
			b.WriteString("### Input\n")
			b.WriteString(prompt.UserMessage)
			b.WriteString("\n")
		}
	}
	return strings.ToValidUTF8(b.String(), "\uFFFD")
}
