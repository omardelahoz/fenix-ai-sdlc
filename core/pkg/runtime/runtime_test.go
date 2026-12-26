package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
)

type mockAIProvider struct {
	name       string
	lastPrompt contracts.Prompt
	response   contracts.Response
	err        error
}

func (m *mockAIProvider) ProviderName() string      { return m.name }
func (m *mockAIProvider) AvailableModels() []string { return []string{"mock-model-v1"} }
func (m *mockAIProvider) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	m.lastPrompt = prompt
	if m.err != nil {
		return contracts.Response{}, m.err
	}
	return m.response, nil
}
func (m *mockAIProvider) Stream(ctx context.Context, prompt contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 1)
	close(ch)
	return ch, nil
}

func TestRunPipeline_DryRunEndToEnd(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	outDir := t.TempDir()

	res, err := RunPipeline(context.Background(), fdlPath, outDir, nil)
	if err != nil {
		t.Fatalf("RunPipeline failed: %v", err)
	}

	if res.Handle == nil || !res.Handle.IsCompleted() {
		t.Fatalf("expected completed ExecutionHandle, got %+v", res.Handle)
	}
	if res.ArchitectureArtifact.Type != "ArchitectureIR" {
		t.Errorf("ArchitectureArtifact.Type = %q, want ArchitectureIR", res.ArchitectureArtifact.Type)
	}
	if len(res.ArchitectureArtifact.Relations.DependsOn) != 1 ||
		res.ArchitectureArtifact.Relations.DependsOn[0] != res.Build.Artifact.ID {
		t.Errorf("expected ArchitectureIR to depend on EngineeringIR %s, got %v",
			res.Build.Artifact.ID, res.ArchitectureArtifact.Relations.DependsOn)
	}

	// Verify all three files exist and are non-empty
	for _, p := range []string{res.Build.ArtifactPath, res.ArchitectureJSONPath, res.BlueprintMDPath} {
		data, readErr := os.ReadFile(p)
		if readErr != nil || len(data) == 0 {
			t.Errorf("expected non-empty output file %s, err=%v", p, readErr)
		}
	}

	// Verify architecture-ir.json parses back as a valid EngineeringArtifact
	rawArch, _ := os.ReadFile(res.ArchitectureJSONPath)
	var parsed ir.EngineeringArtifact
	if err := json.Unmarshal(rawArch, &parsed); err != nil {
		t.Fatalf("failed to unmarshal architecture-ir.json: %v", err)
	}
	if parsed.Metadata.Hash == "" || !strings.HasPrefix(parsed.Metadata.Hash, "sha256:") {
		t.Errorf("expected sha256 hash in metadata, got %q", parsed.Metadata.Hash)
	}
}

func TestRunPipeline_WithMockAIProvider(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "booking-system.fdl")
	outDir := t.TempDir()

	mock := &mockAIProvider{
		name: "mock-llm",
		response: contracts.Response{
			Text:       "# Mocked Architecture\nGenerated from normalized IR.",
			Model:      "mock-model-v1",
			TokenCount: 420,
		},
	}

	res, err := RunPipeline(context.Background(), fdlPath, outDir, mock)
	if err != nil {
		t.Fatalf("RunPipeline with mock failed: %v", err)
	}

	if !strings.Contains(mock.lastPrompt.UserMessage, `"BookingAutomation"`) {
		t.Error("expected normalized EngineeringIR JSON to be passed to AIProvider")
	}
	if res.Handle.Result == nil || res.Handle.Result.TokenCount != 420 || res.Handle.Result.Model != "mock-model-v1" {
		t.Errorf("unexpected handle result: %+v", res.Handle.Result)
	}
}

func TestRunPipeline_ProviderErrorFaultsHandle(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	outDir := t.TempDir()

	mock := &mockAIProvider{
		name: "failing-llm",
		err:  errors.New("provider timeout"),
	}

	_, err := RunPipeline(context.Background(), fdlPath, outDir, mock)
	if err == nil || !strings.Contains(err.Error(), "provider timeout") {
		t.Fatalf("expected provider timeout error, got %v", err)
	}
}
