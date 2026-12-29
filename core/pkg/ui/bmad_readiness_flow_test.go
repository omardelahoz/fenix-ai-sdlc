package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/readiness"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
)

type bmadMockProvider struct {
	responses []string
	idx       int
}

func (p *bmadMockProvider) ProviderName() string        { return "mock" }
func (p *bmadMockProvider) AvailableModels() []string   { return []string{"mock-1"} }
func (p *bmadMockProvider) Stream(_ context.Context, _ contracts.Prompt) (<-chan string, error) {
	ch := make(chan string)
	close(ch)
	return ch, nil
}
func (p *bmadMockProvider) Chat(_ context.Context, _ contracts.Prompt) (contracts.Response, error) {
	if p.idx >= len(p.responses) {
		return contracts.Response{Text: `{"thought":"done","action":"complete_task","params":{"summary":"ok"}}`}, nil
	}
	out := p.responses[p.idx]
	p.idx++
	return contracts.Response{Text: out}, nil
}

func waitForNotRunning(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.RLock()
		r := s.running
		s.mu.RUnlock()
		if !r {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for orchestrator loop to stop")
}

func newTestUIServer(wsDir string, prov contracts.AIProvider) *Server {
	artDir := filepath.Join(wsDir, "_fenix", "artifacts")
	return &Server{
		workspaceDir: wsDir,
		agentsDir:    filepath.Join("..", "..", "..", "fenix-system", "agents"),
		artifactsDir: artDir,
		resolveProv: func(_, _ string) (contracts.AIProvider, error) {
			return prov, nil
		},
		sseClients: make(map[chan LiveEvent]struct{}),
	}
}

func TestBMADReadinessLoop_GapsThenAuditFailThenPassGate(t *testing.T) {
	wsDir := t.TempDir()
	prov := &bmadMockProvider{
		responses: []string{
			// 1. Requirements round 1 finishes with NO docs on disk -> should pause AwaitingUser!
			`{"thought":"finish prematurely","action":"complete_task","params":{"summary":"Drafted idea"}}`,
			// 2. DefinitionAudit fails -> should return to Requirements incrementing round!
			`{"thought":"missing edge cases","action":"complete_task","params":{"summary":"VERDICT: FAIL - Falta definir concurrencia"}}`,
			// 3. DefinitionAudit passes -> should suspend at AwaitingGate with 100%!
			`{"thought":"all verified","action":"complete_task","params":{"summary":"VERDICT: PASS - DEF-01..DEF-07 verificados"}}`,
		},
	}

	srv := newTestUIServer(wsDir, prov)
	rigor := readiness.ClassifyRigor(readiness.RigorInput{IsBrownfield: false, Title: "Reservas"})
	plan := &runtime.OrchestratorPlan{
		ProjectName:     "Reservas",
		ProjectRoot:     wsDir,
		RigorProfile:    &rigor,
		DefinitionRound: 1,
		Status:          "Running",
		Steps: []runtime.OrchestratorPlanStep{
			{Order: 1, StageName: "Requirements", AgentID: "product-analyst", AgentName: "Product Analyst", Goal: "Define", Status: "Pending"},
			{Order: 2, StageName: "DefinitionAudit", AgentID: "solution-architect", AgentName: "Solution Architect", Goal: "Audit", RequiresHumanGate: true, Status: "Pending"},
			{Order: 3, StageName: "Architecture", AgentID: "solution-architect", AgentName: "Solution Architect", Goal: "Arch", RequiresHumanGate: true, Status: "Pending"},
		},
	}
	orch := &runtime.DynamicOrchestrator{
		SystemAgentsDir: srv.agentsDir,
		Provider:        prov,
		Policy:          security.DefaultPermissionPolicy(),
		MaxStepsPerRun:  5,
	}

	// Run 1: Requirements completes with immature docs -> must pause AwaitingUser (NOT advance to DefinitionAudit).
	srv.running = true
	srv.runOrchestratorLoop(orch, plan, 0, "")
	if plan.Status != "AwaitingUser" || plan.ActiveStepIdx != 0 || plan.DefinitionRound != 2 {
		t.Fatalf("expected Requirements gap pause at round 2, got status=%s active=%d round=%d", plan.Status, plan.ActiveStepIdx, plan.DefinitionRound)
	}
	if plan.Readiness == nil || plan.Readiness.Passed {
		t.Fatalf("expected failing readiness report stored on plan, got %+v", plan.Readiness)
	}
	if !strings.Contains(plan.Steps[0].LoopResult.PendingQuestion, "DEF-01") {
		t.Fatalf("expected DEF-01 gap in question, got %q", plan.Steps[0].LoopResult.PendingQuestion)
	}

	// Now write mature docs and run DefinitionAudit -> FAIL verdict must return to Requirements!
	_ = os.MkdirAll(filepath.Join(wsDir, "docs"), 0o755)
	matureDoc := `# Reservas
## Visión y Actores
Problema: gestión manual de reservas. Objetivo: reducir cruces. Roles: Cliente, Admin.
## Alcance
Incluye: reservas y cancelaciones. Fuera de alcance: pagos.
## Reglas de negocio y casos borde
Regla: no doble reserva. Caso borde / Error: sin conexión o conflicto horario.
## Criterios de aceptación
Given cliente autenticado When reserva horario libre Then queda confirmada.
## Requisitos no funcionales e integraciones
Seguridad OAuth2, rendimiento latencia < 200ms, integración correo.
## Stack confirmado
Go, PostgreSQL, aplicación web.
`
	_ = os.WriteFile(filepath.Join(wsDir, "docs", "product-requirements.md"), []byte(matureDoc), 0o644)

	plan.Steps[0].Status = "Completed"
	srv.running = true
	srv.runOrchestratorLoop(orch, plan, 1, "")
	if plan.Status != "AwaitingUser" || plan.ActiveStepIdx != 0 || plan.DefinitionRound != 3 {
		t.Fatalf("expected DefinitionAudit FAIL to return to Requirements at round 3, got status=%s active=%d round=%d", plan.Status, plan.ActiveStepIdx, plan.DefinitionRound)
	}
	if len(plan.HandoffHistory) != 1 || plan.HandoffHistory[0].Kind != "return" {
		t.Fatalf("expected return handoff record, got %+v", plan.HandoffHistory)
	}

	// Now DefinitionAudit passes -> must suspend at AwaitingGate with Score 100 and DEF-08 PASS!
	srv.running = true
	srv.runOrchestratorLoop(orch, plan, 1, "")
	if plan.Status != "AwaitingGate" || plan.ActiveStepIdx != 1 || plan.Steps[1].Status != "AwaitingGate" {
		t.Fatalf("expected DefinitionAudit PASS to suspend at AwaitingGate, got status=%s active=%d step=%s", plan.Status, plan.ActiveStepIdx, plan.Steps[1].Status)
	}
	if plan.Readiness == nil || !plan.Readiness.Passed || plan.Readiness.Score != 100 || !plan.Readiness.IndependentApproved {
		t.Fatalf("expected 100%% independently approved readiness report, got %+v", plan.Readiness)
	}
}

func TestBMADReadiness_HumanOverridePersistsDecisionAndAdvances(t *testing.T) {
	wsDir := t.TempDir()
	prov := &bmadMockProvider{
		responses: []string{
			`{"thought":"arch done","action":"complete_task","params":{"summary":"Architecture draft"}}`,
		},
	}
	srv := newTestUIServer(wsDir, prov)
	rigor := readiness.ClassifyRigor(readiness.RigorInput{IsBrownfield: false, Title: "OverrideDemo"})
	srv.activePlan = &runtime.OrchestratorPlan{
		ProjectName:     "OverrideDemo",
		ProjectRoot:     wsDir,
		RigorProfile:    &rigor,
		DefinitionRound: 2,
		ActiveStepIdx:   0,
		Status:          "AwaitingUser",
		Steps: []runtime.OrchestratorPlanStep{
			{Order: 1, StageName: "Requirements", AgentID: "product-analyst", AgentName: "Product Analyst", Status: "AwaitingUser", LoopResult: &runtime.AgentLoopResult{PendingQuestion: "Gaps", PendingOptions: []string{"Refinar con product-analyst (siguiente ronda)", "Aprobar y continuar"}}},
			{Order: 2, StageName: "DefinitionAudit", AgentID: "solution-architect", AgentName: "Solution Architect", RequiresHumanGate: true, Status: "Pending"},
			{Order: 3, StageName: "Architecture", AgentID: "solution-architect", AgentName: "Solution Architect", RequiresHumanGate: true, Status: "Pending"},
		},
	}

	body, _ := json.Marshal(map[string]string{
		"decision": "override_readiness",
		"comment":  "MVP interno, acepto brechas",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/orchestrate/resume", bytes.NewReader(body))
	w := httptest.NewRecorder()
	srv.handleOrchestrateResume(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d: %s", w.Code, w.Body.String())
	}
	waitForNotRunning(t, srv)

	if !srv.activePlan.DefinitionHumanOverride || srv.activePlan.Readiness == nil || !srv.activePlan.Readiness.HumanOverride {
		t.Fatalf("expected DefinitionHumanOverride=true and readiness.HumanOverride=true, got %+v", srv.activePlan.Readiness)
	}
	if srv.activePlan.Steps[0].Status != "Completed" || srv.activePlan.Steps[1].Status != "Completed" {
		t.Fatalf("expected Requirements and DefinitionAudit completed after override, got req=%s audit=%s", srv.activePlan.Steps[0].Status, srv.activePlan.Steps[1].Status)
	}
	if srv.activePlan.ActiveStepIdx != 2 || srv.activePlan.Steps[2].Status != "AwaitingGate" {
		t.Fatalf("expected Architecture step reached and awaiting gate, got active=%d arch=%s", srv.activePlan.ActiveStepIdx, srv.activePlan.Steps[2].Status)
	}

	decisions, err := runtime.LoadDecisions(wsDir)
	if err != nil || len(decisions) != 1 || decisions[0].Decision != "READINESS_OVERRIDE" {
		t.Fatalf("expected READINESS_OVERRIDE recorded in _fenix/decisions.json, got err=%v decisions=%+v", err, decisions)
	}
}
