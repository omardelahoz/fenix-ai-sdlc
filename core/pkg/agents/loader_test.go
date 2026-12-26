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

	backend, err := FindAgent(agentsDir, "BackendDeveloper")
	if err != nil {
		t.Fatalf("FindAgent(BackendDeveloper alias) failed: %v", err)
	}
	if backend.ID != "backend-developer" || backend.Name != "Backend Developer" || backend.Version != "1.2.0" || backend.Role != "backend" {
		t.Errorf("unexpected backend-developer metadata: id=%q name=%q version=%q role=%q", backend.ID, backend.Name, backend.Version, backend.Role)
	}
	if len(backend.TriggersOn) == 0 || len(backend.Next) == 0 || backend.Next[0] != "CodeReviewAgent" {
		t.Errorf("expected triggers.on and next=[CodeReviewAgent], got triggers=%v next=%v", backend.TriggersOn, backend.Next)
	}
	if cov, ok := backend.Quality.CoverageThreshold(); !ok || cov != 90 {
		t.Errorf("expected backend coverage threshold 90, got %d (applicable=%v)", cov, ok)
	}
	if warn, ok := backend.Quality.WarningsThreshold(); !ok || warn != 0 {
		t.Errorf("expected backend literal warnings threshold 0, got %d (applicable=%v)", warn, ok)
	}

	// Verify CodeReviewAgent alias resolves to code-reviewer
	reviewer := ResolveForProcessor(list, "CodeReviewAgent")
	if reviewer == nil || reviewer.ID != "code-reviewer" {
		t.Fatalf("expected CodeReviewAgent to resolve to code-reviewer, got %+v", reviewer)
	}

	// Verify zero-sentinel semantics on non-code agent (product-analyst: compile=optional, coverage=0, complexity=0)
	analyst, err := FindAgent(agentsDir, "product-analyst")
	if err != nil {
		t.Fatalf("FindAgent(product-analyst) failed: %v", err)
	}
	if _, ok := analyst.Quality.CoverageThreshold(); ok {
		t.Errorf("expected product-analyst coverage=0 with compile=optional to be non-applicable (N/A)")
	}
	if _, ok := analyst.Quality.ComplexityThreshold(); ok {
		t.Errorf("expected product-analyst maxCyclomatic=0 with compile=optional to be non-applicable (N/A)")
	}
	if warn, ok := analyst.Quality.WarningsThreshold(); !ok || warn != 0 {
		t.Errorf("expected product-analyst warnings.allowed=0 to remain literal 0, got %d (%v)", warn, ok)
	}

	// Verify database-expert YAML fix (warnings.allowed=0, syntax=required, migrations=safe_only)
	db, err := FindAgent(agentsDir, "database-expert")
	if err != nil {
		t.Fatalf("FindAgent(database-expert) failed: %v", err)
	}
	if db.Quality.Syntax != "required" || db.Quality.Migrations != "safe_only" {
		t.Errorf("unexpected database-expert quality: %+v", db.Quality)
	}
	if warn, ok := db.Quality.WarningsThreshold(); !ok || warn != 0 {
		t.Errorf("expected database-expert warnings.allowed=0, got %d (%v)", warn, ok)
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
