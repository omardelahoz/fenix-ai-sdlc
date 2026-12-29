package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
)

func TestContinuityArtifacts_PersistDecisionsRoadmapAndContext(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "docs", "product-requirements.md"), []byte("# PRD"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "Code", "Backend"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "Code", "Backend", "App.sln"), []byte(""), 0o644)

	decisions, err := AppendDecision(root, DecisionRecord{
		StageName: "Architecture",
		Type:      "human_gate",
		Decision:  "approve",
		Comment:   "Approved .NET 10 + Flutter + Next.js",
	})
	if err != nil || len(decisions) != 1 {
		t.Fatalf("AppendDecision failed: err=%v len=%d", err, len(decisions))
	}

	plan := &OrchestratorPlan{
		ProjectName:   "MochilaDemo",
		ProjectRoot:   root,
		ActiveStepIdx: 1,
		ExecutionMode: "native-stage",
		Status:        "AwaitingUser",
		Steps: []OrchestratorPlanStep{
			{Order: 1, StageName: "Architecture", AgentID: "solution-architect", AgentName: "Solution Architect", Status: "Completed", LastProvider: "codex-cli", LoopResult: &AgentLoopResult{Summary: "Designed blueprint"}},
			{Order: 2, StageName: "Frontend", AgentID: "frontend-developer", AgentName: "Frontend Developer", Status: "AwaitingUser", LastProvider: "antigravity-cli", LoopResult: &AgentLoopResult{FilesTouched: []string{"Code/Web/page.tsx"}, PendingQuestion: "Run flutter?"}},
		},
	}

	packet, err := WriteContinuityArtifacts(plan, 1, decisions)
	if err != nil {
		t.Fatalf("WriteContinuityArtifacts failed: %v", err)
	}
	for _, want := range []string{"docs/product-requirements.md", "Code/Backend/App.sln", "Approved .NET 10 + Flutter + Next.js", "codex-cli", "antigravity-cli", "Code/Web/page.tsx", "Git: **not initialized**"} {
		if !strings.Contains(packet, want) {
			t.Errorf("continuity packet missing %q:\n%s", want, packet)
		}
	}

	roadmapRaw, err := os.ReadFile(filepath.Join(root, "_fenix", "ROADMAP.md"))
	if err != nil {
		t.Fatalf("expected _fenix/ROADMAP.md: %v", err)
	}
	roadmap := string(roadmapRaw)
	if !strings.Contains(roadmap, "- [x] `[0]` **Architecture**") || !strings.Contains(roadmap, "- [!] `[1]` **Frontend**") {
		t.Fatalf("unexpected ROADMAP.md content:\n%s", roadmap)
	}
}

func TestRunNativeStage_RunsInProjectRootAndParsesResultFile(t *testing.T) {
	root := t.TempDir()
	var capturedWorkDir string
	var capturedLines []string

	prof, ok := ResolveNativeCLIProfile("codex-cli", "frontend-developer")
	if !ok {
		t.Fatal("expected codex-cli native profile")
	}

	res := RunNativeStage(context.Background(), NativeStageConfig{
		Profile:           prof,
		Agent:             &agents.AgentSpec{ID: "frontend-developer", Name: "Frontend Developer", Mission: "Build UI", Skills: "Next.js & Flutter"},
		ProjectRoot:       root,
		StageName:         "Frontend",
		Goal:              "Implement web and mobile views",
		ContinuityContext: "docs/ux-specification.md exists",
		OnOutputLine: func(line string) {
			capturedLines = append(capturedLines, line)
		},
		ExecCommand: func(_ context.Context, workDir, binary string, args []string, stdin string, onLine func(string)) (string, string, error) {
			capturedWorkDir = workDir
			if binary != "codex" || !strings.Contains(stdin, "Next.js & Flutter") || !strings.Contains(stdin, "docs/ux-specification.md exists") {
				t.Errorf("unexpected invocation: bin=%s args=%v stdin_len=%d", binary, args, len(stdin))
			}
			onLine("building components...")
			rp := StageResultPath(root, "Frontend")
			payload := `{"schema_version":"1","status":"completed","summary":"Built web app","files_touched":["Code/Web/app/page.tsx"]}`
			if err := os.WriteFile(rp, []byte(payload), 0o644); err != nil {
				t.Fatal(err)
			}
			return "done", "", nil
		},
	})

	if capturedWorkDir != root {
		t.Fatalf("expected WorkDir=%q, got %q", root, capturedWorkDir)
	}
	if len(capturedLines) != 1 || capturedLines[0] != "building components..." {
		t.Fatalf("expected streamed output line, got %+v", capturedLines)
	}
	if res.Status != AgentStatusCompleted || res.Summary != "Built web app" || len(res.FilesTouched) != 1 {
		t.Fatalf("unexpected stage result: %+v", res)
	}
}

func TestResolveNativeCLIProfile_LeastPrivilegeReadOnly(t *testing.T) {
	prof, ok := ResolveNativeCLIProfile("codex-cli", "code-reviewer")
	if !ok {
		t.Fatal("expected codex-cli profile")
	}
	joined := strings.Join(prof.BaseArgs, " ")
	if !strings.Contains(joined, "read-only") {
		t.Fatalf("expected read-only sandbox for code-reviewer, got %q", joined)
	}

	// Authoring roles (product-analyst, solution-architect) need workspace-write to save docs/ and StageResult.
	for _, agentID := range []string{"product-analyst", "solution-architect"} {
		wp, ok := ResolveNativeCLIProfile("codex-cli", agentID)
		if !ok {
			t.Fatalf("expected codex-cli profile for %s", agentID)
		}
		if !strings.Contains(strings.Join(wp.BaseArgs, " "), "workspace-write") {
			t.Fatalf("expected workspace-write sandbox for %s, got %q", agentID, strings.Join(wp.BaseArgs, " "))
		}
	}
}
