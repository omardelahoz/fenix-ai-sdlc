package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
)

func TestLoadExistingPlan_RecoversOrphanedRunningStateAndLogs(t *testing.T) {
	wsDir := t.TempDir()
	artDir := filepath.Join(wsDir, "_fenix", "artifacts")
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		t.Fatal(err)
	}

	plan := runtime.OrchestratorPlan{
		ProjectName:   "OrphanDemo",
		ProjectRoot:   wsDir,
		ActiveStepIdx: 1,
		Status:        "Running",
		Steps: []runtime.OrchestratorPlanStep{
			{Order: 1, StageName: "Requirements", AgentID: "product-analyst", AgentName: "Product Analyst", Status: "Completed"},
			{Order: 2, StageName: "Frontend", AgentID: "frontend-developer", AgentName: "Frontend Developer", Status: "Running"},
		},
	}
	raw, _ := json.MarshalIndent(plan, "", "  ")
	if err := os.WriteFile(filepath.Join(artDir, "orchestrator-plan.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	srv := &Server{
		workspaceDir: wsDir,
		artifactsDir: artDir,
		sseClients:   make(map[chan LiveEvent]struct{}),
	}
	srv.loadExistingPlan()

	if srv.activePlan == nil {
		t.Fatalf("expected activePlan to be loaded")
	}
	if srv.activePlan.Status != "AwaitingUser" {
		t.Fatalf("expected orphaned Running plan to recover to AwaitingUser, got %q", srv.activePlan.Status)
	}
	if srv.activePlan.Steps[1].Status != "AwaitingUser" {
		t.Fatalf("expected active orphaned step to recover to AwaitingUser, got %q", srv.activePlan.Steps[1].Status)
	}
	if srv.activePlan.Steps[1].LoopResult == nil || !strings.Contains(srv.activePlan.Steps[1].LoopResult.PendingQuestion, "se detuvo") {
		t.Fatalf("expected recovery question on active step, got %+v", srv.activePlan.Steps[1].LoopResult)
	}

	logBytes, err := os.ReadFile(filepath.Join(wsDir, "_fenix", "fenix.log"))
	if err != nil {
		t.Fatalf("expected fenix.log to be written: %v", err)
	}
	if !strings.Contains(string(logBytes), "recovered orphaned Running plan") {
		t.Fatalf("expected recovery entry in fenix.log, got %q", string(logBytes))
	}
}
