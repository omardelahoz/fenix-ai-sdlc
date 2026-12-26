package runtime

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/policies"
)

type capturePromptProvider struct {
	lastPrompt contracts.Prompt
	reply      string
}

func (p *capturePromptProvider) Chat(_ context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	p.lastPrompt = prompt
	return contracts.Response{Text: p.reply, Model: "capture-mock", FinishReason: "stop", TokenCount: 42}, nil
}

func (p *capturePromptProvider) Stream(_ context.Context, _ contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 1)
	ch <- p.reply
	close(ch)
	return ch, nil
}

func (p *capturePromptProvider) ProviderName() string    { return "capture-mock" }
func (p *capturePromptProvider) AvailableModels() []string { return []string{"capture-mock"} }

func TestGovernedPilot_BackendDeveloperExact13PoliciesAndEvidence(t *testing.T) {
	systemRoot := filepath.Join("..", "..", "..", "fenix-system")
	agentList, err := agents.LoadAllAgents(filepath.Join(systemRoot, "agents"))
	if err != nil {
		t.Fatalf("LoadAllAgents failed: %v", err)
	}
	resolver, _, err := policies.NewPolicyResolver(systemRoot)
	if err != nil {
		t.Fatalf("NewPolicyResolver failed: %v", err)
	}

	k := kernel.NewKernel()
	if err := k.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer k.Shutdown(context.Background())

	prov := &capturePromptProvider{reply: "# Backend Implementation\n\nClean code and unit tests verified."}
	reg := NewProcessorRegistry(k, prov)
	outDir := t.TempDir()

	engine := NewWDLEngine(k, reg, AutoApproveGateHandler).
		WithOutputDir(outDir).
		WithAgents(agentList).
		WithPolicyResolver(resolver)

	pipeline := &grammar.PipelineNode{
		Name: "BackendPilot",
		Stages: []*grammar.StageNode{
			{
				Name:      "Implementation",
				Processor: &grammar.ProcessorNode{Name: "BackendProcessor"},
			},
		},
	}

	testIR := &ir.EngineeringIR{SchemaVersion: "1.0", Product: ir.ProductIR{ID: "prod:pilot", Name: "PilotApp"}}
	art, _ := ir.NewArtifact("EngineeringIR", "v1.0.0", "test", ir.ArtifactRelations{}, testIR)

	report, err := engine.ExecutePipeline(context.Background(), "PilotWorkflow", pipeline, ProcessorInput{
		SourceArtifact: art,
		IR:             testIR,
	})
	if err != nil {
		t.Fatalf("ExecutePipeline failed: %v", err)
	}
	if report.Status != "Completed" || len(report.Stages) != 1 || len(report.Stages[0].Processors) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}

	prec := report.Stages[0].Processors[0]
	if prec.AgentID != "backend-developer" || prec.AgentVersion != "1.2.0" {
		t.Errorf("expected backend-developer@1.2.0, got %s@%s", prec.AgentID, prec.AgentVersion)
	}
	if len(prec.AppliedPolicies) != 13 {
		t.Errorf("expected exactly 13 applied policies for backend-developer, got %d", len(prec.AppliedPolicies))
	}
	if prec.PolicyManifestSHA == "" {
		t.Errorf("expected PolicyManifestSHA to be recorded")
	}
	if len(prec.Validations) < 3 {
		t.Errorf("expected real validation evidences, got %d", len(prec.Validations))
	}

	// Ensure each policy marker appears exactly once (no duplication in prompt)
	for _, polRef := range prec.AppliedPolicies {
		marker := "<!-- policy:" + polRef + " "
		count := strings.Count(prov.lastPrompt.SystemMessage, marker)
		if count != 1 {
			t.Errorf("expected policy %s once in SystemMessage, found %d times", polRef, count)
		}
	}
}

func TestGovernedPilot_SecretsValidatorBlocksTransition(t *testing.T) {
	systemRoot := filepath.Join("..", "..", "..", "fenix-system")
	agentList, _ := agents.LoadAllAgents(filepath.Join(systemRoot, "agents"))
	resolver, _, _ := policies.NewPolicyResolver(systemRoot)

	k := kernel.NewKernel()
	_ = k.Initialize(context.Background())
	defer k.Shutdown(context.Background())

	// Simulate an LLM output that accidentally includes a hardcoded API secret
	prov := &capturePromptProvider{reply: "export OPENAI_API_KEY=sk-1234567890abcdefghijklmnop"}
	reg := NewProcessorRegistry(k, prov)

	engine := NewWDLEngine(k, reg, AutoApproveGateHandler).
		WithOutputDir(t.TempDir()).
		WithAgents(agentList).
		WithPolicyResolver(resolver)

	pipeline := &grammar.PipelineNode{
		Name: "SecretLeakTest",
		Stages: []*grammar.StageNode{
			{Name: "Implementation", Processor: &grammar.ProcessorNode{Name: "BackendProcessor"}},
		},
	}

	testIR := &ir.EngineeringIR{SchemaVersion: "1.0", Product: ir.ProductIR{ID: "prod:leak", Name: "LeakApp"}}
	art, _ := ir.NewArtifact("EngineeringIR", "v1.0.0", "test", ir.ArtifactRelations{}, testIR)

	report, err := engine.ExecutePipeline(context.Background(), "LeakWorkflow", pipeline, ProcessorInput{
		SourceArtifact: art,
		IR:             testIR,
	})
	if err == nil || !strings.Contains(err.Error(), "quality gate blocked") {
		t.Fatalf("expected SecretsScanValidator to block pipeline, got err=%v", err)
	}
	if report.Status != "Failed" {
		t.Errorf("expected report status Failed, got %s", report.Status)
	}
}

func TestGovernedPipeline_RealCodeGenAndGoTestExecution(t *testing.T) {
	systemRoot := filepath.Join("..", "..", "..", "fenix-system")
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	agentList, err := agents.LoadAllAgents(filepath.Join(systemRoot, "agents"))
	if err != nil {
		t.Fatalf("LoadAllAgents failed: %v", err)
	}
	resolver, _, err := policies.NewPolicyResolver(systemRoot)
	if err != nil {
		t.Fatalf("NewPolicyResolver failed: %v", err)
	}

	k := kernel.NewKernel()
	if err := k.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer k.Shutdown(context.Background())

	outDir := t.TempDir()
	buildRes, err := RunBuild(fdlPath, outDir)
	if err != nil {
		t.Fatalf("RunBuild failed: %v", err)
	}

	prov := NewDryRunProvider()
	reg := NewProcessorRegistry(k, prov)
	engine := NewWDLEngine(k, reg, AutoApproveGateHandler).
		WithOutputDir(outDir).
		WithAgents(agentList).
		WithPolicyResolver(resolver).
		WithCodeGenContext(fdlPath, prov)

	pipeline := &grammar.PipelineNode{
		Name: "RealCodeAndTestE2E",
		Stages: []*grammar.StageNode{
			{
				Name:      "Implementation",
				Processor: &grammar.ProcessorNode{Name: "BackendProcessor"},
			},
			{
				Name:         "Testing",
				Dependencies: []string{"Implementation"},
				Processor:    &grammar.ProcessorNode{Name: "TestProcessor"},
			},
		},
	}

	report, err := engine.ExecutePipeline(context.Background(), "E2EWorkflow", pipeline, ProcessorInput{
		SourceArtifact: buildRes.Artifact,
		IR:             buildRes.EngineeringIR,
	})
	if err != nil {
		t.Fatalf("ExecutePipeline failed: %v", err)
	}
	if report.GeneratedDir == "" || len(report.GeneratedFiles) == 0 {
		t.Fatalf("expected generated files on disk, got dir=%q files=%v", report.GeneratedDir, report.GeneratedFiles)
	}

	var foundAutoTest bool
	for _, st := range report.Stages {
		if st.StageName == "Testing" {
			for _, pr := range st.Processors {
				for _, ev := range pr.Validations {
					if ev.ValidatorID == "AutoTestSuiteValidator" && ev.ControlID == "TST-01" {
						foundAutoTest = true
						if ev.Status != "PASS" {
							t.Errorf("expected AutoTestSuiteValidator PASS, got %s (%s)", ev.Status, ev.Reason)
						}
					}
				}
			}
		}
	}
	if !foundAutoTest {
		t.Fatalf("expected AutoTestSuiteValidator evidence in Testing stage")
	}
}

type selfHealingMockProvider struct {
	sawRepairPrompt bool
}

func (p *selfHealingMockProvider) Chat(_ context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	// If this is a CodeEmitter prompt: return broken test on first attempt, fixed code on repair attempt.
	if strings.Contains(prompt.SystemMessage, "Code Emitter") {
		if strings.Contains(prompt.UserMessage, "Self-Healing Attempt 1") {
			p.sawRepairPrompt = true
			fixedBundle := `{
  "product_name": "SelfHealApp",
  "summary": "Fixed Add function",
  "files": [
    {"path": "go.mod", "language": "go", "purpose": "module", "content": "module example.com/selfheal\n\ngo 1.22\n"},
    {"path": "calc.go", "language": "go", "purpose": "calc", "content": "package selfheal\n\nfunc Add(a, b int) int { return a + b }\n"},
    {"path": "calc_test.go", "language": "go", "purpose": "tests", "content": "package selfheal\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { if Add(2, 3) != 5 { t.Fatalf(\"got %d, want 5\", Add(2, 3)) } }\n"}
  ]
}`
			return contracts.Response{Text: fixedBundle, Model: "heal-mock", FinishReason: "stop", TokenCount: 50}, nil
		}
		brokenBundle := `{
  "product_name": "SelfHealApp",
  "summary": "Initial buggy implementation",
  "files": [
    {"path": "go.mod", "language": "go", "purpose": "module", "content": "module example.com/selfheal\n\ngo 1.22\n"},
    {"path": "calc.go", "language": "go", "purpose": "calc", "content": "package selfheal\n\nfunc Add(a, b int) int { return a - b }\n"},
    {"path": "calc_test.go", "language": "go", "purpose": "tests", "content": "package selfheal\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { if Add(2, 3) != 5 { t.Fatalf(\"got %d, want 5\", Add(2, 3)) } }\n"}
  ]
}`
		return contracts.Response{Text: brokenBundle, Model: "heal-mock", FinishReason: "stop", TokenCount: 50}, nil
	}
	return contracts.Response{Text: "# Stage Output\n\nCompleted cleanly.", Model: "heal-mock", FinishReason: "stop", TokenCount: 20}, nil
}

func (p *selfHealingMockProvider) Stream(_ context.Context, _ contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 1)
	close(ch)
	return ch, nil
}
func (p *selfHealingMockProvider) ProviderName() string    { return "heal-mock" }
func (p *selfHealingMockProvider) AvailableModels() []string { return []string{"heal-mock"} }

func TestGovernedPipeline_SelfHealingFixesFailingGoTests(t *testing.T) {
	systemRoot := filepath.Join("..", "..", "..", "fenix-system")
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	agentList, err := agents.LoadAllAgents(filepath.Join(systemRoot, "agents"))
	if err != nil {
		t.Fatalf("LoadAllAgents failed: %v", err)
	}
	resolver, _, err := policies.NewPolicyResolver(systemRoot)
	if err != nil {
		t.Fatalf("NewPolicyResolver failed: %v", err)
	}

	k := kernel.NewKernel()
	if err := k.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer k.Shutdown(context.Background())

	outDir := t.TempDir()
	buildRes, err := RunBuild(fdlPath, outDir)
	if err != nil {
		t.Fatalf("RunBuild failed: %v", err)
	}

	prov := &selfHealingMockProvider{}
	reg := NewProcessorRegistry(k, prov)
	engine := NewWDLEngine(k, reg, AutoApproveGateHandler).
		WithOutputDir(outDir).
		WithAgents(agentList).
		WithPolicyResolver(resolver).
		WithCodeGenContext(fdlPath, prov).
		WithMaxHealAttempts(2)

	pipeline := &grammar.PipelineNode{
		Name: "SelfHealingE2E",
		Stages: []*grammar.StageNode{
			{Name: "Implementation", Processor: &grammar.ProcessorNode{Name: "BackendProcessor"}},
			{Name: "Testing", Dependencies: []string{"Implementation"}, Processor: &grammar.ProcessorNode{Name: "TestProcessor"}},
		},
	}

	report, err := engine.ExecutePipeline(context.Background(), "HealWorkflow", pipeline, ProcessorInput{
		SourceArtifact: buildRes.Artifact,
		IR:             buildRes.EngineeringIR,
	})
	if err != nil {
		t.Fatalf("expected self-healing to recover failing tests, got err=%v", err)
	}
	if !prov.sawRepairPrompt {
		t.Fatalf("expected provider to receive Self-Healing Attempt 1 repair prompt with test failure output")
	}
	if report.Status != "Completed" {
		t.Fatalf("expected Completed after self-healing, got %s", report.Status)
	}

	var healed int
	for _, st := range report.Stages {
		if st.StageName == "Testing" {
			for _, pr := range st.Processors {
				healed = pr.SelfHealAttempts
			}
		}
	}
	if healed != 1 {
		t.Errorf("expected SelfHealAttempts == 1, got %d", healed)
	}
}
