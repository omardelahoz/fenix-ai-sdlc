package tools

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
)

func TestExecutor_WriteReadPatchAndConfinement(t *testing.T) {
	root := t.TempDir()
	exec, err := NewExecutor(root, "backend-developer", security.DefaultPermissionPolicy())
	if err != nil {
		t.Fatalf("NewExecutor failed: %v", err)
	}

	// 1. Write file inside project -> ALLOW
	wRec := exec.Execute(context.Background(), 1, "backend-developer", ToolCall{
		Action: ToolWriteFile,
		Params: map[string]any{"path": "src/app.txt", "content": "hello world\n"},
	})
	if !wRec.Success || wRec.GuardDecision != string(security.DecisionAllow) {
		t.Fatalf("expected write_file ALLOW, got %+v", wRec)
	}

	// 2. Patch file inside project -> ALLOW
	pRec := exec.Execute(context.Background(), 2, "backend-developer", ToolCall{
		Action: ToolPatchFile,
		Params: map[string]any{"path": "src/app.txt", "target": "world", "replacement": "fenix"},
	})
	if !pRec.Success {
		t.Fatalf("expected patch_file success, got %+v", pRec)
	}

	// 3. Read file back
	rRec := exec.Execute(context.Background(), 3, "backend-developer", ToolCall{
		Action: ToolReadFile,
		Params: map[string]any{"path": "src/app.txt"},
	})
	if !rRec.Success || !strings.Contains(rRec.Output, "hello fenix") {
		t.Fatalf("expected patched content, got %+v", rRec)
	}

	// 4. Attempt to write outside ProjectRoot -> DENY by ExecutionGuard Tier-1
	outsidePath := filepath.Join(filepath.Dir(root), "escape.txt")
	dRec := exec.Execute(context.Background(), 4, "backend-developer", ToolCall{
		Action: ToolWriteFile,
		Params: map[string]any{"path": outsidePath, "content": "nope"},
	})
	if dRec.Success || dRec.GuardDecision != string(security.DecisionDeny) {
		t.Fatalf("expected outside-project write DENY, got %+v", dRec)
	}
}

func TestExecutor_RoleRestrictionAndCollaborationTools(t *testing.T) {
	root := t.TempDir()
	exec, err := NewExecutor(root, "product-analyst", security.DefaultPermissionPolicy())
	if err != nil {
		t.Fatalf("NewExecutor failed: %v", err)
	}

	// product-analyst should NOT be allowed to run shell commands
	cmdRec := exec.Execute(context.Background(), 1, "product-analyst", ToolCall{
		Action: ToolRunCommand,
		Params: map[string]any{"command": "go", "args": []string{"test", "./..."}},
	})
	if cmdRec.Success || cmdRec.GuardRuleID != "TOOL-NOT-ALLOWED" {
		t.Fatalf("expected TOOL-NOT-ALLOWED for product-analyst run_command, got %+v", cmdRec)
	}

	// ask_user should pause cleanly
	askRec := exec.Execute(context.Background(), 2, "product-analyst", ToolCall{
		Action: ToolAskUser,
		Params: map[string]any{
			"question": "¿Qué base de datos prefieres?",
			"options":  []any{"PostgreSQL", "SQLite"},
		},
	})
	if !askRec.Success || !askRec.NeedsUserInput || len(askRec.QuestionOpts) != 2 {
		t.Fatalf("expected NeedsUserInput with 2 options, got %+v", askRec)
	}

	// check_environment with mock probe
	exec.EnvProbe = func(_ context.Context, binary string, _ []string) (string, string, bool) {
		if binary == "docker" {
			return "/usr/bin/docker", "Docker 26.0", true
		}
		return "", "", false
	}
	envRec := exec.Execute(context.Background(), 3, "product-analyst", ToolCall{
		Action: ToolCheckEnvironment,
		Params: map[string]any{"required_stacks": []any{"PostgreSQL"}},
	})
	if !envRec.Success || !strings.Contains(envRec.Output, "PostgreSQL") {
		t.Fatalf("expected preflight output mentioning missing PostgreSQL, got %+v", envRec)
	}

	// product-analyst MUST be blocked from creating Azure DevOps projects (devops-engineer only)
	projRec := exec.Execute(context.Background(), 4, "product-analyst", ToolCall{
		Action: ToolBoardSync,
		Params: map[string]any{"op": "create_project", "organization_url": "https://dev.azure.com/org", "project": "MochilaApp"},
	})
	if projRec.Success || projRec.GuardRuleID != "ROLE-BOUNDARY-DEVOPS-ONLY" {
		t.Fatalf("expected ROLE-BOUNDARY-DEVOPS-ONLY deny for product-analyst create_project, got %+v", projRec)
	}
}
