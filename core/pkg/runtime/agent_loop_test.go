package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/tools"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/validators"
)

type scriptedProvider struct {
	responses []string
	idx       int
}

func (p *scriptedProvider) Chat(_ context.Context, _ contracts.Prompt) (contracts.Response, error) {
	if p.idx >= len(p.responses) {
		return contracts.Response{Text: `{"thought":"done","action":"complete_task","params":{"summary":"finished"}}`}, nil
	}
	txt := p.responses[p.idx]
	p.idx++
	return contracts.Response{Text: txt}, nil
}

func (p *scriptedProvider) Stream(_ context.Context, _ contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 1)
	close(ch)
	return ch, nil
}

func (p *scriptedProvider) ProviderName() string      { return "scripted-mock" }
func (p *scriptedProvider) AvailableModels() []string { return []string{"mock-1"} }

func TestRunAgentLoop_WriteVerifySelfHealAndComplete(t *testing.T) {
	root := t.TempDir()
	exec, err := tools.NewExecutor(root, "backend-developer", security.DefaultPermissionPolicy())
	if err != nil {
		t.Fatalf("NewExecutor failed: %v", err)
	}

	prov := &scriptedProvider{
		responses: []string{
			"```json\n{\"thought\":\"create service\",\"action\":\"write_file\",\"params\":{\"path\":\"src/service.cs\",\"content\":\"public class Svc {}\"}}\n```",
			`{"thought":"ready for check","action":"complete_task","params":{"summary":"created service"}}`,
			`{"thought":"fix missing method after verify fail","action":"patch_file","params\":{\"path\":\"src/service.cs\",\"target\":\"{}\",\"replacement\":\"{ public int Ping() => 1; }\"}}`,
			`{"thought":"fixed and verified","action":"complete_task","params":{"summary":"service fixed and passing"}}`,
		},
	}
	// Fix JSON escaping on step 3 cleanly
	prov.responses[2] = `{"thought":"fix missing method","action":"patch_file","params":{"path":"src/service.cs","target":"{}","replacement":"{ public int Ping() => 1; }"}}`

	verifyCalls := 0
	verifier := func(_ context.Context, _ *AgentLoopResult) []validators.ValidationEvidence {
		verifyCalls++
		if verifyCalls == 1 {
			return []validators.ValidationEvidence{{
				ValidatorID:   "BuildValidator",
				ControlID:     "QG-02",
				ToolOrCommand: "dotnet test",
				Status:        validators.StatusFail,
				Reason:        "missing Ping() method",
				Mandatory:     true,
			}}
		}
		return []validators.ValidationEvidence{{
			ValidatorID:   "BuildValidator",
			ControlID:     "QG-02",
			ToolOrCommand: "dotnet test",
			Status:        validators.StatusPass,
			Reason:        "all tests passed",
			Mandatory:     true,
		}}
	}

	res := RunAgentLoop(context.Background(), AgentLoopConfig{
		Agent:            &agents.AgentSpec{ID: "backend-developer", Name: "Backend Developer"},
		Provider:         prov,
		Executor:         exec,
		ProjectRoot:      root,
		Goal:             "Build C# service",
		MaxSteps:         10,
		MaxVerifyRetries: 2,
		Verifier:         verifier,
	})

	if res.Status != AgentStatusCompleted {
		t.Fatalf("expected Completed after self-heal, got %s (err=%s)", res.Status, res.Error)
	}
	if res.VerifyRetries != 1 {
		t.Errorf("expected 1 verify retry, got %d", res.VerifyRetries)
	}
	raw, _ := os.ReadFile(filepath.Join(root, "src", "service.cs"))
	if !strings.Contains(string(raw), "Ping()") {
		t.Errorf("expected patched file on disk, got %q", string(raw))
	}
}

func TestRunAgentLoop_MidFlightAskUserAndResume(t *testing.T) {
	root := t.TempDir()
	exec, err := tools.NewExecutor(root, "solution-architect", security.DefaultPermissionPolicy())
	if err != nil {
		t.Fatalf("NewExecutor failed: %v", err)
	}

	prov := &scriptedProvider{
		responses: []string{
			`{"thought":"need database choice","action":"ask_user","params":{"question":"¿PostgreSQL en Docker o SQLite local?","options":["Docker PostgreSQL","SQLite local"]}}`,
			`{"thought":"user chose SQLite","action":"complete_task","params":{"summary":"Architecture set to SQLite"}}`,
		},
	}

	res1 := RunAgentLoop(context.Background(), AgentLoopConfig{
		Agent:       &agents.AgentSpec{ID: "solution-architect", Name: "Solution Architect"},
		Provider:    prov,
		Executor:    exec,
		ProjectRoot: root,
		Goal:        "Design architecture",
	})
	if res1.Status != AgentStatusAwaitingUser || !strings.Contains(res1.PendingQuestion, "SQLite") {
		t.Fatalf("expected AwaitingUser with database question, got %+v", res1)
	}

	// Resume with user's answer
	resumedHistory := append(res1.History, contracts.Message{Role: "user", Content: "SQLite local"})
	res2 := RunAgentLoop(context.Background(), AgentLoopConfig{
		Agent:       &agents.AgentSpec{ID: "solution-architect", Name: "Solution Architect"},
		Provider:    prov,
		Executor:    exec,
		ProjectRoot: root,
		Goal:        "Design architecture",
		History:     resumedHistory,
	})
	if res2.Status != AgentStatusCompleted {
		t.Fatalf("expected Completed after resuming with user answer, got %+v", res2)
	}
}

func TestDynamicOrchestrator_GreenfieldAndBrownfieldPlans(t *testing.T) {
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	orch := &DynamicOrchestrator{
		SystemAgentsDir: agentsDir,
		EnvProbe: func(_ context.Context, binary string, _ []string) (string, string, bool) {
			if binary == "git" || binary == "dotnet" {
				return "/bin/" + binary, "8.0", true
			}
			return "", "", false
		},
	}

	// 1. Greenfield project -> full multi-specialist plan including Database, UIUX, Backend, Testing, Review, Deployment
	gfDir := t.TempDir()
	gfPlan, err := orch.SynthesizePlan(context.Background(), OrchestrateRequest{
		ProjectName:     "MochilaApp",
		ProjectRoot:     gfDir,
		RequestType:     "greenfield",
		Title:           "App escolar con backend .NET y PostgreSQL",
		Description:     "Aplicación web y móvil con base de datos PostgreSQL",
		RequestedStacks: []string{".NET 8", "PostgreSQL", "Flutter"},
	})
	if err != nil {
		t.Fatalf("SynthesizePlan greenfield failed: %v", err)
	}
	if gfPlan.IsBrownfield {
		t.Errorf("expected IsBrownfield=false for empty dir")
	}
	if !gfPlan.Preflight.HasBlockers {
		t.Errorf("expected preflight blockers for missing PostgreSQL & Flutter")
	}
	if len(gfPlan.Steps) < 8 {
		t.Errorf("expected full SDLC plan (>=8 steps), got %d: %+v", len(gfPlan.Steps), gfPlan.Steps)
	}

	// 2. Brownfield bugfix -> targeted plan skipping full greenfield Discovery
	bfDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(bfDir, "package.json"), []byte(`{"name":"existing-web","dependencies":{"react":"18.0.0"}}`), 0o644)
	_ = os.MkdirAll(filepath.Join(bfDir, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(bfDir, "src", "index.ts"), []byte("export const x = 1;"), 0o644)

	bfPlan, err := orch.SynthesizePlan(context.Background(), OrchestrateRequest{
		ProjectName: "ExistingWeb",
		ProjectRoot: bfDir,
		RequestType: "bug",
		Title:       "Corregir doble cobro en checkout",
		Description: "Botón de pago dispara dos peticiones",
	})
	if err != nil {
		t.Fatalf("SynthesizePlan brownfield failed: %v", err)
	}
	if !bfPlan.IsBrownfield {
		t.Errorf("expected IsBrownfield=true for existing package.json repo")
	}
	for _, s := range bfPlan.Steps {
		if s.StageName == "Discovery" {
			t.Errorf("expected brownfield bugfix to skip full greenfield Discovery")
		}
	}
}

func TestDynamicOrchestrator_DetectsMissingReferencedFileAndAsksUser(t *testing.T) {
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "MochilaApp-Spec.md"), []byte("# Real spec"), 0o644)

	orch := &DynamicOrchestrator{SystemAgentsDir: agentsDir}
	plan, err := orch.SynthesizePlan(context.Background(), OrchestrateRequest{
		ProjectName: "MochilaApp",
		ProjectRoot: dir,
		Title:       "Iniciar proyecto",
		Description: "Usa el archivo MochilaApp-FENIX.md como especificación inicial",
	})
	if err != nil {
		t.Fatalf("SynthesizePlan failed: %v", err)
	}
	if plan.Status != "AwaitingUser" {
		t.Fatalf("expected plan.Status=AwaitingUser when referenced file is missing, got %s", plan.Status)
	}
	if len(plan.Steps) == 0 || plan.Steps[0].LoopResult == nil {
		t.Fatalf("expected step 0 AwaitingUser LoopResult")
	}
	q := plan.Steps[0].LoopResult.PendingQuestion
	if !strings.Contains(q, "MochilaApp-FENIX.md") || !strings.Contains(q, "MochilaApp-Spec.md") {
		t.Errorf("expected question to mention missing file and actual file, got: %s", q)
	}
}
