package wizard

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/host"
)

type stubProvider struct {
	text string
	err  error
}

func (s *stubProvider) ProviderName() string      { return "stub-llm" }
func (s *stubProvider) AvailableModels() []string { return []string{"stub-1"} }
func (s *stubProvider) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	if s.err != nil {
		return contracts.Response{}, s.err
	}
	return contracts.Response{Text: s.text, Model: "stub-1"}, nil
}
func (s *stubProvider) Stream(ctx context.Context, prompt contracts.Prompt) (<-chan string, error) {
	ch := make(chan string)
	close(ch)
	return ch, nil
}

func TestCreateProject_DeterministicWithCodeGen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "clinic-app")
	res, err := CreateProject(context.Background(), NewProjectOptions{
		Name:         "Clinic Booking",
		Dir:          dir,
		Idea:         "App de reservas médicas con recordatorios por SMS",
		ProviderName: "antigravity-cli",
		GenerateCode: true,
	})
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	if res.ProductName != "ClinicBooking" {
		t.Errorf("ProductName = %q, want ClinicBooking", res.ProductName)
	}
	if res.CodeFiles == 0 {
		t.Error("expected generated code files in src/")
	}

	for _, p := range []string{res.FDLPath, res.WDLPath, res.ConfigPath, filepath.Join(res.CodeDir, "go.mod")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected file %s: %v", p, err)
		}
	}

	ws, err := host.LoadWorkspace(dir)
	if err != nil || ws.Validation.HasErrors() {
		t.Fatalf("created workspace must be valid: err=%v hasErrors=%v", err, ws.Validation.HasErrors())
	}
}

func TestCreateProject_SynthesizesFDLAndFallsBackOnInvalidOutput(t *testing.T) {
	t.Run("uses valid LLM FDL", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "coffee-shop")
		validFDL := "product CoffeeShop\n\nvision\n    Specialty coffee ordering.\n\nfeature Orders\n    story PlaceOrder\n        requirement\n            Customer places a coffee order\n"
		res, err := CreateProject(context.Background(), NewProjectOptions{
			Name:         "CoffeeShop",
			Dir:          dir,
			Idea:         "Online coffee shop",
			ProviderName: "stub-llm",
			Provider:     &stubProvider{text: "```fdl\n" + validFDL + "```"},
		})
		if err != nil {
			t.Fatalf("CreateProject failed: %v", err)
		}
		if !res.UsedLLM {
			t.Error("expected UsedLLM=true when LLM returns valid FDL")
		}
	})

	t.Run("falls back to deterministic FDL on invalid LLM output", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "fallback-app")
		res, err := CreateProject(context.Background(), NewProjectOptions{
			Name:         "FallbackApp",
			Dir:          dir,
			Idea:         "Some idea",
			ProviderName: "stub-llm",
			Provider:     &stubProvider{text: "not valid fdl at all!!!"},
		})
		if err != nil {
			t.Fatalf("CreateProject should fall back cleanly, got error: %v", err)
		}
		if res.UsedLLM {
			t.Error("expected UsedLLM=false when falling back")
		}
	})
}
