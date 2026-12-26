package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
)

type mockAIProvider struct {
	name       string
	calls      int
	lastPrompt contracts.Prompt
	response   contracts.Response
	err        error
}

func (m *mockAIProvider) ProviderName() string      { return m.name }
func (m *mockAIProvider) AvailableModels() []string { return []string{"mock-model-v1"} }
func (m *mockAIProvider) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	m.calls++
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

func TestRunPipeline_ArtifactCacheHitAndAgentInjection(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	outDir := t.TempDir()

	agentSpec, err := agents.FindAgent(agentsDir, "backend-developer")
	if err != nil {
		t.Fatalf("FindAgent failed: %v", err)
	}

	mock := &mockAIProvider{
		name: "cache-test-llm",
		response: contracts.Response{
			Text:       "# Cached Architecture\nGenerated once.",
			Model:      "mock-v1",
			TokenCount: 100,
		},
	}

	// 1st run: cache MISS, invokes AIProvider with agent system prompt
	res1, err := RunPipelineWithOptions(context.Background(), PipelineOptions{
		FDLPath:  fdlPath,
		OutDir:   outDir,
		Provider: mock,
		Agent:    agentSpec,
	})
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	if res1.CacheHit {
		t.Error("expected first run to be a cache miss")
	}
	if mock.calls != 1 {
		t.Errorf("expected 1 AIProvider call, got %d", mock.calls)
	}
	if !strings.Contains(mock.lastPrompt.SystemMessage, "Backend Developer") {
		t.Error("expected agent system prompt to be injected")
	}

	// 2nd run with same FDL: cache HIT, AIProvider must NOT be called again
	res2, err := RunPipelineWithOptions(context.Background(), PipelineOptions{
		FDLPath:  fdlPath,
		OutDir:   outDir,
		Provider: mock,
		Agent:    agentSpec,
	})
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !res2.CacheHit || !res2.Handle.CacheHit {
		t.Error("expected second run to be a cache hit")
	}
	if mock.calls != 1 {
		t.Errorf("expected AIProvider not to be called on cache hit, got %d calls", mock.calls)
	}

	// 3rd run with NoCache=true: forces fresh AIProvider invocation
	res3, err := RunPipelineWithOptions(context.Background(), PipelineOptions{
		FDLPath:  fdlPath,
		OutDir:   outDir,
		Provider: mock,
		NoCache:  true,
	})
	if err != nil {
		t.Fatalf("third run failed: %v", err)
	}
	if res3.CacheHit {
		t.Error("expected NoCache run to bypass cache")
	}
	if mock.calls != 2 {
		t.Errorf("expected 2 total AIProvider calls after NoCache, got %d", mock.calls)
	}
}
