package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/codegen"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

func TestRunGenerate_DryRunPreviewAndApply(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	outDir := t.TempDir()
	targetDir := filepath.Join(t.TempDir(), "todoapp")

	// 1. Preview mode (Apply=false): must NOT write targetDir files
	preview, err := RunGenerate(context.Background(), CodeGenOptions{
		FDLPath:   fdlPath,
		OutDir:    outDir,
		TargetDir: targetDir,
		Apply:     false,
	})
	if err != nil {
		t.Fatalf("RunGenerate preview failed: %v", err)
	}
	if preview.Applied {
		t.Error("expected Applied=false in preview mode")
	}
	if len(preview.Changes) < 10 {
		t.Errorf("expected >= 10 planned files, got %d", len(preview.Changes))
	}
	if _, statErr := os.Stat(filepath.Join(targetDir, "go.mod")); statErr == nil {
		t.Error("preview mode should not write files to targetDir")
	}

	// 2. Apply mode (Apply=true): writes real Go project files
	applied, err := RunGenerate(context.Background(), CodeGenOptions{
		FDLPath:   fdlPath,
		OutDir:    outDir,
		TargetDir: targetDir,
		Apply:     true,
	})
	if err != nil {
		t.Fatalf("RunGenerate apply failed: %v", err)
	}
	if !applied.Applied || applied.Artifact.Type != "CodeBundleIR" {
		t.Errorf("unexpected applied result: applied=%v type=%q", applied.Applied, applied.Artifact.Type)
	}
	for _, rel := range []string{"go.mod", "cmd/server/main.go", "internal/domain/models.go", "README.md"} {
		if _, statErr := os.Stat(filepath.Join(targetDir, rel)); statErr != nil {
			t.Errorf("expected generated file %s: %v", rel, statErr)
		}
	}
}

func TestRunGenerate_WithMockLLMProvider(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	outDir := t.TempDir()
	targetDir := filepath.Join(t.TempDir(), "llm-out")

	mock := &mockAIProvider{
		name: "mock-llm",
		response: contracts.Response{
			Text: "```json\n{\"product_name\":\"TodoApp\",\"summary\":\"LLM generated\",\"files\":[{\"path\":\"main.go\",\"language\":\"go\",\"purpose\":\"entry\",\"content\":\"package main\\nfunc main() {}\\n\"}]}\n```",
			Model: "mock-coder",
		},
	}

	res, err := RunGenerate(context.Background(), CodeGenOptions{
		FDLPath:   fdlPath,
		OutDir:    outDir,
		TargetDir: targetDir,
		Provider:  mock,
		Apply:     true,
	})
	if err != nil {
		t.Fatalf("RunGenerate with mock LLM failed: %v", err)
	}
	if len(res.Changes) != 1 || res.Changes[0].Action != codegen.ActionCreate {
		t.Errorf("unexpected changes: %+v", res.Changes)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "main.go")); err != nil {
		t.Errorf("expected main.go written: %v", err)
	}
}
