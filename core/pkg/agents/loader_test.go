package agents

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAllAgents_FenixSystem(t *testing.T) {
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	list, err := LoadAllAgents(agentsDir)
	if err != nil {
		t.Fatalf("LoadAllAgents failed: %v", err)
	}

	if len(list) < 2 {
		t.Fatalf("expected at least 2 agents, got %d", len(list))
	}

	backend, err := FindAgent(agentsDir, "backend-developer")
	if err != nil {
		t.Fatalf("FindAgent(backend-developer) failed: %v", err)
	}
	if backend.Name != "Backend Developer" || backend.Version != "1.0.0" || backend.Role != "backend" {
		t.Errorf("unexpected backend-developer metadata: %+v", backend)
	}
	if len(backend.Forbidden) == 0 || len(backend.OutputsRequired) == 0 {
		t.Errorf("expected forbidden constraints and required outputs, got forbidden=%v outputs=%v",
			backend.Forbidden, backend.OutputsRequired)
	}
	prompt := backend.SystemPrompt()
	if !strings.Contains(prompt, "Backend Developer") || !strings.Contains(prompt, "ModifyArchitecture") {
		t.Errorf("unexpected system prompt: %s", prompt)
	}
}
