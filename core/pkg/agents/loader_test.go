package agents

import (
	"os"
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

	if len(list) < 9 {
		t.Fatalf("expected at least 9 core agents, got %d", len(list))
	}

	requiredIDs := []string{
		"product-analyst",
		"ui-ux-designer",
		"solution-architect",
		"backend-developer",
		"frontend-developer",
		"database-expert",
		"qa-engineer",
		"code-reviewer",
		"devops-engineer",
	}
	for _, id := range requiredIDs {
		a, err := FindAgent(agentsDir, id)
		if err != nil {
			t.Fatalf("expected core agent %q: %v", id, err)
		}
		if a.Name == "" || a.Mission == "" || a.Behavior == "" || a.Checklist == "" {
			t.Errorf("agent %q is missing required spec files (name=%q mission=%q behaviorLen=%d checklistLen=%d)",
				id, a.Name, a.Mission, len(a.Behavior), len(a.Checklist))
		}
	}

	uiux := ResolveForProcessor(list, "UIUXProcessor")
	if uiux == nil || uiux.ID != "ui-ux-designer" {
		t.Fatalf("expected UIUXProcessor to resolve to ui-ux-designer, got %+v", uiux)
	}
	if !strings.Contains(uiux.SystemPrompt(), "XAML") {
		t.Errorf("expected ui-ux-designer SystemPrompt to include XAML guidance")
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
	if !strings.Contains(prompt, "Backend Developer") || !strings.Contains(prompt, "ModifyArchitecture") || !strings.Contains(prompt, "Quality Checklist") {
		t.Errorf("unexpected system prompt: %s", prompt)
	}
}

func TestLoadLayeredAgents_ProjectOverrideAndCustom(t *testing.T) {
	systemDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	projectDir := t.TempDir()

	// 1. Add custom project agent
	customDir := filepath.Join(projectDir, "flutter-developer")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customDir, "agent.md"), []byte("---\nid: flutter-developer\nname: Flutter Developer\nversion: 1.0.0\nrole: mobile\nlevel: specialist\nmission: Build Flutter mobile screens.\ntags:\n  - flutter\n---\n# Flutter Developer\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Override base backend-developer
	overrideDir := filepath.Join(projectDir, "backend-developer")
	if err := os.MkdirAll(overrideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(overrideDir, "agent.md"), []byte("---\nid: backend-developer\nname: Custom Backend Developer\nversion: 2.0.0\nrole: backend\nlevel: principal\nmission: Follow Acme Corp backend rules.\n---\n# Custom Backend\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	layered, err := LoadLayeredAgents(systemDir, projectDir)
	if err != nil {
		t.Fatalf("LoadLayeredAgents failed: %v", err)
	}

	var foundCustom, foundOverride bool
	for _, a := range layered {
		if a.ID == "flutter-developer" && a.SourceLayer == "project" {
			foundCustom = true
		}
		if a.ID == "backend-developer" && a.Name == "Custom Backend Developer" && a.SourceLayer == "project" {
			foundOverride = true
		}
	}
	if !foundCustom || !foundOverride {
		t.Fatalf("expected custom agent and project override, got foundCustom=%v foundOverride=%v", foundCustom, foundOverride)
	}
}
