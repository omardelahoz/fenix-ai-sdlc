package security

import (
	"path/filepath"
	"testing"
)

func TestExecutionGuard_ThreeTierPermissions(t *testing.T) {
	root := t.TempDir()
	guard, err := NewExecutionGuard(root)
	if err != nil {
		t.Fatalf("NewExecutionGuard failed: %v", err)
	}

	// 1. DENY: Deletion or access outside project root
	d := guard.Evaluate(ActionRequest{Kind: ActionDeleteFile, TargetPath: filepath.Join(root, "..", "other-project", "file.go")})
	if d.Decision != DecisionDeny {
		t.Errorf("expected DENY for delete outside project, got %+v", d)
	}

	// 2. DENY: Destructive PowerShell / shell commands
	d = guard.Evaluate(ActionRequest{Kind: ActionRunCommand, Command: "powershell", Args: []string{"Remove-Item", "-Recurse", "-Force", "C:\\"}})
	if d.Decision != DecisionDeny {
		t.Errorf("expected DENY for Remove-Item, got %+v", d)
	}

	// 3. DENY: Direct push to main
	d = guard.Evaluate(ActionRequest{Kind: ActionGitOp, GitOp: "push", GitBranch: "main"})
	if d.Decision != DecisionDeny {
		t.Errorf("expected DENY for push to main, got %+v", d)
	}

	// 4. ASK: Delete inside project requires human approval
	d = guard.Evaluate(ActionRequest{Kind: ActionDeleteFile, TargetPath: filepath.Join(root, "old.go")})
	if d.Decision != DecisionAsk {
		t.Errorf("expected ASK for delete inside project, got %+v", d)
	}

	// 5. ASK: Installing dependencies requires human approval
	d = guard.Evaluate(ActionRequest{Kind: ActionRunCommand, Command: "npm", Args: []string{"install", "lodash"}})
	if d.Decision != DecisionAsk {
		t.Errorf("expected ASK for npm install, got %+v", d)
	}

	// 6. ALLOW: Safe build/test, feature branch push, PR creation, and board operations
	allowCases := []ActionRequest{
		{Kind: ActionReadFile, TargetPath: filepath.Join(root, "main.go")},
		{Kind: ActionRunCommand, Command: "go", Args: []string{"test", "-cover", "./..."}},
		{Kind: ActionRunCommand, Command: "dotnet", Args: []string{"test"}},
		{Kind: ActionGitOp, GitOp: "clone"},
		{Kind: ActionGitOp, GitOp: "push", GitBranch: "fenix/feat-001"},
		{Kind: ActionGitOp, GitOp: "create-pr"},
		{Kind: ActionBoardOp, BoardAction: "move-story-in-progress"},
	}
	for _, tc := range allowCases {
		got := guard.Evaluate(tc)
		if got.Decision != DecisionAllow {
			t.Errorf("expected ALLOW for %+v, got %+v", tc, got)
		}
	}
}
