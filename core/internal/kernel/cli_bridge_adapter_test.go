package kernel

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

// TestCLIBridgeHelperProcess is invoked as a mock CLI subprocess by TestCLIBridgeAdapter_*.
func TestCLIBridgeHelperProcess(t *testing.T) {
	mode := os.Getenv("FENIX_CLI_TEST_MODE")
	if mode == "" {
		return
	}

	stdinBytes, _ := io.ReadAll(os.Stdin)
	switch mode {
	case "echo":
		fmt.Printf("CLI-OK: %s", strings.TrimSpace(string(stdinBytes)))
	case "stream":
		fmt.Println("line-1")
		fmt.Println("line-2")
	case "fail":
		fmt.Fprintln(os.Stderr, "not logged in")
		os.Exit(1)
	}
	os.Exit(0)
}

func TestCLIBridgeAdapter_ChatAndStream(t *testing.T) {
	// Test Chat
	adapter := NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:   "mock-cli",
		Binary: os.Args[0],
		Args:   []string{"-test.run=TestCLIBridgeHelperProcess"},
		Model:  "sub-v1",
		Env:    map[string]string{"FENIX_CLI_TEST_MODE": "echo"},
	})

	resp, err := adapter.Chat(context.Background(), contracts.Prompt{
		SystemMessage: "System rule",
		UserMessage:   `{"product":"TodoApp"}`,
	})
	if err != nil {
		t.Fatalf("CLIBridge Chat failed: %v", err)
	}
	if !strings.Contains(resp.Text, "CLI-OK:") || !strings.Contains(resp.Text, `"TodoApp"`) {
		t.Errorf("unexpected Chat output: %q", resp.Text)
	}
	if resp.Model != "sub-v1" {
		t.Errorf("Model = %q, want sub-v1", resp.Model)
	}

	// Test Stream
	streamAdapter := NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:   "mock-cli",
		Binary: os.Args[0],
		Args:   []string{"-test.run=TestCLIBridgeHelperProcess"},
		Env:    map[string]string{"FENIX_CLI_TEST_MODE": "stream"},
	})

	ch, err := streamAdapter.Stream(context.Background(), contracts.Prompt{UserMessage: "hi"})
	if err != nil {
		t.Fatalf("CLIBridge Stream failed: %v", err)
	}
	var out strings.Builder
	for chunk := range ch {
		out.WriteString(chunk)
	}
	if !strings.Contains(out.String(), "line-1") || !strings.Contains(out.String(), "line-2") {
		t.Errorf("unexpected Stream output: %q", out.String())
	}
}

func TestCLIBridgeAdapter_ErrorIncludesLoginHint(t *testing.T) {
	adapter := NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:      "codex-cli",
		Binary:    os.Args[0],
		Args:      []string{"-test.run=TestCLIBridgeHelperProcess"},
		Env:       map[string]string{"FENIX_CLI_TEST_MODE": "fail"},
		LoginHint: "codex login",
	})

	_, err := adapter.Chat(context.Background(), contracts.Prompt{UserMessage: "test"})
	if err == nil {
		t.Fatal("expected error from failing CLI")
	}
	if !strings.Contains(err.Error(), "not logged in") || !strings.Contains(err.Error(), "codex login") {
		t.Errorf("expected stderr + login hint in error, got: %v", err)
	}
}

func TestCLIBridgeAdapter_SanitizesInvalidUTF8(t *testing.T) {
	raw := "valid-\xff\xfe-señal"
	formatted := formatCLIPrompt(contracts.Prompt{
		SystemMessage: "sys \x80 rule",
		Messages:      []contracts.Message{{Role: "user", Content: raw}},
		UserMessage:   raw,
	})
	if !utf8.ValidString(formatted) {
		t.Fatalf("expected formatCLIPrompt output to be valid UTF-8, got %q", formatted)
	}
	if !strings.Contains(formatted, "señal") {
		t.Errorf("expected valid UTF-8 text to be preserved, got %q", formatted)
	}

	adapter := NewCLIBridgeAdapter(&contracts.CLIBridgeConfig{
		Name:   "mock-cli",
		Binary: os.Args[0],
		Args:   []string{"-test.run=TestCLIBridgeHelperProcess"},
		Env:    map[string]string{"FENIX_CLI_TEST_MODE": "echo"},
	})
	resp, err := adapter.Chat(context.Background(), contracts.Prompt{UserMessage: raw})
	if err != nil {
		t.Fatalf("CLIBridge Chat failed: %v", err)
	}
	if !utf8.ValidString(resp.Text) {
		t.Fatalf("expected echoed stdin to be valid UTF-8, got %q", resp.Text)
	}
}
