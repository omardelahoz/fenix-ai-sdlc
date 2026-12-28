package runtime

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
)

func testSystemAgentsDir() string {
	return filepath.Join("..", "..", "..", "fenix-system", "agents")
}

func TestDynamicOrchestrator_BlocksSelfHandoff(t *testing.T) {
	root := t.TempDir()
	orch := &DynamicOrchestrator{
		SystemAgentsDir: testSystemAgentsDir(),
		Provider: &scriptedProvider{
			responses: []string{
				`{"thought":"loop self","action":"handoff","params":{"target_agent":"solution-architect","reason":"waiting on myself"}}`,
			},
		},
		Policy:         security.DefaultPermissionPolicy(),
		MaxStepsPerRun: 5,
	}
	plan := &OrchestratorPlan{
		ProjectName: "Demo",
		ProjectRoot: root,
		Steps: []OrchestratorPlanStep{
			{Order: 1, StageName: "Architecture", AgentID: "solution-architect", AgentName: "Solution Architect", Goal: "Design", Status: "Pending"},
		},
	}

	res, err := orch.ExecuteStep(context.Background(), plan, 0, "")
	if err != nil {
		t.Fatalf("ExecuteStep failed: %v", err)
	}
	if res.Status != AgentStatusAwaitingUser || plan.Status != "AwaitingUser" || plan.Steps[0].Status != "AwaitingUser" {
		t.Fatalf("expected self-handoff to pause in AwaitingUser, got res=%s plan=%s step=%s", res.Status, plan.Status, plan.Steps[0].Status)
	}
	if !strings.Contains(strings.ToLower(res.PendingQuestion), "a sí mismo") {
		t.Fatalf("unexpected pending question: %q", res.PendingQuestion)
	}
	if len(plan.HandoffHistory) != 1 || plan.HandoffHistory[0].Kind != "blocked_self" || plan.HandoffHistory[0].Timestamp == "" {
		t.Fatalf("expected blocked_self audit record with timestamp, got %+v", plan.HandoffHistory)
	}
}

func TestDynamicOrchestrator_BlocksRepeatingHandoffCycle(t *testing.T) {
	root := t.TempDir()
	orch := &DynamicOrchestrator{
		SystemAgentsDir: testSystemAgentsDir(),
		Provider: &scriptedProvider{
			responses: []string{
				`{"thought":"handoff 1","action":"handoff","params":{"target_agent":"product-analyst","reason":"need reqs"}}`,
				`{"thought":"handoff back","action":"handoff","params":{"target_agent":"solution-architect","reason":"done"}}`,
				`{"thought":"handoff 2 repeat","action":"handoff","params":{"target_agent":"product-analyst","reason":"still need reqs"}}`,
			},
		},
		Policy:         security.DefaultPermissionPolicy(),
		MaxStepsPerRun: 5,
	}
	plan := &OrchestratorPlan{
		ProjectName: "Demo",
		ProjectRoot: root,
		Steps: []OrchestratorPlanStep{
			{Order: 1, StageName: "Discovery", AgentID: "product-analyst", AgentName: "Product Analyst", Goal: "Discovery", Status: "Pending"},
			{Order: 2, StageName: "Requirements", AgentID: "product-analyst", AgentName: "Product Analyst", Goal: "Reqs", Status: "Completed"},
			{Order: 3, StageName: "Architecture", AgentID: "solution-architect", AgentName: "Solution Architect", Goal: "Arch", Status: "Pending"},
		},
	}

	res1, err := orch.ExecuteStep(context.Background(), plan, 2, "")
	if err != nil {
		t.Fatalf("step 1 failed: %v", err)
	}
	if res1.Status != AgentStatusHandedOff || plan.ActiveStepIdx != 0 {
		t.Fatalf("expected first handoff to Discovery (0), got status=%s active=%d", res1.Status, plan.ActiveStepIdx)
	}

	res2, err := orch.ExecuteStep(context.Background(), plan, 0, "")
	if err != nil {
		t.Fatalf("step 2 failed: %v", err)
	}
	if res2.Status != AgentStatusHandedOff || plan.ActiveStepIdx != 2 {
		t.Fatalf("expected handoff back to Architecture (2), got status=%s active=%d", res2.Status, plan.ActiveStepIdx)
	}

	res3, err := orch.ExecuteStep(context.Background(), plan, 2, "")
	if err != nil {
		t.Fatalf("step 3 failed: %v", err)
	}
	if res3.Status != AgentStatusAwaitingUser || plan.Status != "AwaitingUser" {
		t.Fatalf("expected repeated handoff cycle to pause in AwaitingUser, got res=%s plan=%s", res3.Status, plan.Status)
	}
	if !strings.Contains(strings.ToLower(res3.PendingQuestion), "bucle de handoffs") {
		t.Fatalf("unexpected pending question: %q", res3.PendingQuestion)
	}
	if len(plan.HandoffHistory) != 3 {
		t.Fatalf("expected 3 handoff records (return, handoff, blocked_cycle), got %+v", plan.HandoffHistory)
	}
	if plan.HandoffHistory[0].Kind != "return" || plan.HandoffHistory[1].Kind != "handoff" || plan.HandoffHistory[2].Kind != "blocked_cycle" {
		t.Fatalf("unexpected handoff kinds: %+v", plan.HandoffHistory)
	}
}
