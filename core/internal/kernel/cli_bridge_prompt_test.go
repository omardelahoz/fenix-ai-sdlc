package kernel

import (
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

func TestFormatCLIPrompt_DeduplicatesTrailingUserMessage(t *testing.T) {
	p := contracts.Prompt{
		SystemMessage: "sys",
		Messages: []contracts.Message{
			{Role: "user", Content: "same payload"},
		},
		UserMessage: "same payload",
	}
	out := formatCLIPrompt(p)
	if count := strings.Count(out, "same payload"); count != 1 {
		t.Fatalf("expected trailing UserMessage to appear once, got %d in %q", count, out)
	}
	if strings.Contains(out, "### Input") {
		t.Fatalf("did not expect duplicate ### Input section: %q", out)
	}
}
