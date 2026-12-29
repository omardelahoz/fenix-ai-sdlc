package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/boards"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/boards/azuredevops"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/envcheck"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/readiness"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/tools"
)

// handleEnvCheck runs host Environment Preflight for the active project and returns detected/missing tools.
func (s *Server) handleEnvCheck(w http.ResponseWriter, r *http.Request) {
	var stacks []string
	if r.Method == http.MethodPost {
		var body struct {
			RequiredStacks []string `json:"required_stacks"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		stacks = body.RequiredStacks
	} else if q := strings.TrimSpace(r.URL.Query().Get("stacks")); q != "" {
		for _, p := range strings.Split(q, ",") {
			if t := strings.TrimSpace(p); t != "" {
				stacks = append(stacks, t)
			}
		}
	}

	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	if len(stacks) == 0 {
		if rawSpec, err := os.ReadFile(filepath.Join(wsDir, "PROJECT_SPEC.md")); err == nil && len(rawSpec) > 0 {
			stacks = append(stacks, string(rawSpec))
		}
		if s.db != nil {
			if p, err := s.db.FindProjectByPath(wsDir); err == nil && p != nil && p.Description != "" {
				stacks = append(stacks, p.Description)
			}
		}
	}

	rep := envcheck.RunPreflight(r.Context(), stacks)
	s.mu.Lock()
	s.lastPreflight = rep
	s.mu.Unlock()

	s.broadcast("env.preflight", map[string]any{
		"has_blockers": rep.HasBlockers,
		"missing":      len(rep.Missing),
		"summary":      rep.Summary,
	})
	writeJSON(w, http.StatusOK, rep)
}

// handleEnvCheckNote saves a non-blocking human instruction/connection hint for missing local tools
// into _fenix/decisions.json so all agents receive it automatically without blocking the workflow.
func (s *Server) handleEnvCheckNote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	note := strings.TrimSpace(body.Note)
	if note == "" {
		note = "Usuario indicó continuar sin herramientas locales faltantes (la IA puede instalarlas o usar conexión externa)."
	}

	s.mu.Lock()
	wsDir := s.workspaceDir
	plan := s.activePlan
	s.mu.Unlock()

	if _, err := runtime.AppendDecision(wsDir, runtime.DecisionRecord{
		StageName: "EnvironmentPreflight",
		Type:      "env_preflight",
		Decision:  "CONTINUE_WITH_NOTE",
		Comment:   note,
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if plan != nil {
		s.mu.Lock()
		s.syncPlanToReportLocked(plan)
		s.mu.Unlock()
	}

	s.broadcast("env.preflight.note", map[string]any{"note": note})
	writeJSON(w, http.StatusOK, map[string]any{"status": "saved", "note": note})
}

// handleOrchestrate synthesizes and starts a self-managing DynamicOrchestrator run (ADR-0023).
func (s *Server) handleOrchestrate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var body struct {
		Title           string   `json:"title"`
		Description     string   `json:"description"`
		RequestType     string   `json:"request_type"`
		RequestedStacks []string `json:"requested_stacks"`
		Provider        string   `json:"provider"`
		CreateGitBranch bool     `json:"create_git_branch"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "an execution is already running"})
		return
	}
	wsDir := s.workspaceDir
	agentsDir := s.agentsDir
	activeProjID := s.activeProjectID
	provName := body.Provider
	if provName == "" {
		provName = s.defaultProvider
	}
	s.mu.Unlock()

	projName := filepath.Base(wsDir)
	projDesc := body.Description
	if s.db != nil {
		if p, err := s.db.FindProjectByPath(wsDir); err == nil && p != nil {
			if p.Name != "" {
				projName = p.Name
			}
			if projDesc == "" {
				projDesc = p.Description
			}
		}
	}
	if projDesc == "" {
		if rawSpec, err := os.ReadFile(filepath.Join(wsDir, "PROJECT_SPEC.md")); err == nil {
			projDesc = string(rawSpec)
		}
	}
	if strings.TrimSpace(body.Title) == "" {
		body.Title = projName
	}

	prov, err := s.resolveProv(provName, "")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	orch := &runtime.DynamicOrchestrator{
		SystemAgentsDir: agentsDir,
		Provider:        prov,
		Policy:          s.loadProjectPermissions(activeProjID),
		Board:           s.resolveProjectBoard(activeProjID),
		MaxStepsPerRun:  100,
		ExecutionMode:   s.resolveExecutionMode(),
		OnOutputLine: func(stageName, line string) {
			s.logEventLocked("[%s] %s", stageName, line)
		},
		OnToolStep: func(stageName string, rec tools.ToolExecutionRecord) {
			s.mu.Lock()
			s.toolLog = append(s.toolLog, rec)
			if len(s.toolLog) > 200 {
				s.toolLog = s.toolLog[len(s.toolLog)-200:]
			}
			s.saveToolLogLocked()
			s.mu.Unlock()
			s.broadcast("tool.executed", map[string]any{
				"stage":          stageName,
				"agent":          rec.AgentID,
				"tool":           rec.Tool,
				"summary":        rec.Summary,
				"guard_decision": rec.GuardDecision,
				"success":        rec.Success,
				"exit_code":      rec.ExitCode,
			})
		},
	}

	plan, err := orch.SynthesizePlan(r.Context(), runtime.OrchestrateRequest{
		ProjectName:     projName,
		ProjectRoot:     wsDir,
		RequestType:     body.RequestType,
		Title:           body.Title,
		Description:     projDesc,
		RequestedStacks: body.RequestedStacks,
		CreateGitBranch: body.CreateGitBranch,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	s.mu.Lock()
	s.activePlan = plan
	s.lastPreflight = plan.Preflight
	s.toolLog = nil
	s.runStartedAt = time.Now().UTC()
	if plan.Status == "AwaitingUser" {
		s.running = false
		s.syncPlanToReportLocked(plan)
		s.mu.Unlock()
		if len(plan.Steps) > 0 && plan.Steps[0].LoopResult != nil {
			s.broadcast("agent.ask_user", map[string]any{
				"stage":    plan.Steps[0].StageName,
				"agent":    plan.Steps[0].AgentID,
				"question": plan.Steps[0].LoopResult.PendingQuestion,
				"options":  plan.Steps[0].LoopResult.PendingOptions,
			})
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"status": "awaiting_user",
			"plan":   plan,
		})
		return
	}
	s.running = true
	s.syncPlanToReportLocked(plan)
	s.mu.Unlock()

	s.broadcast("plan.created", map[string]any{
		"project":    plan.ProjectName,
		"brownfield": plan.IsBrownfield,
		"steps":      len(plan.Steps),
	})

	go s.runOrchestratorLoop(orch, plan, 0, "")

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status": "started",
		"plan":   plan,
	})
}

// startOrchestratorForRequest unifies /api/requests and /api/clarifications/answer onto DynamicOrchestrator.
func (s *Server) startOrchestratorForRequest(ctx context.Context, req runtime.OrchestrateRequest, provName string) (*runtime.OrchestratorPlan, error) {
	s.mu.RLock()
	agentsDir := s.agentsDir
	activeProjID := s.activeProjectID
	if provName == "" {
		provName = s.defaultProvider
	}
	s.mu.RUnlock()

	prov, err := s.resolveProv(provName, "")
	if err != nil {
		return nil, err
	}

	orch := &runtime.DynamicOrchestrator{
		SystemAgentsDir: agentsDir,
		Provider:        prov,
		Policy:          s.loadProjectPermissions(activeProjID),
		Board:           s.resolveProjectBoard(activeProjID),
		MaxStepsPerRun:  100,
		ExecutionMode:   s.resolveExecutionMode(),
		OnOutputLine: func(stageName, line string) {
			s.logEventLocked("[%s] %s", stageName, line)
		},
		OnToolStep: func(stageName string, rec tools.ToolExecutionRecord) {
			s.mu.Lock()
			s.toolLog = append(s.toolLog, rec)
			if len(s.toolLog) > 200 {
				s.toolLog = s.toolLog[len(s.toolLog)-200:]
			}
			s.saveToolLogLocked()
			s.mu.Unlock()
			s.broadcast("tool.executed", map[string]any{
				"stage":          stageName,
				"agent":          rec.AgentID,
				"tool":           rec.Tool,
				"summary":        rec.Summary,
				"guard_decision": rec.GuardDecision,
				"success":        rec.Success,
				"exit_code":      rec.ExitCode,
			})
		},
	}

	plan, err := orch.SynthesizePlan(ctx, req)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.activePlan = plan
	s.lastPreflight = plan.Preflight
	s.toolLog = nil
	s.runStartedAt = time.Now().UTC()
	if plan.Status == "AwaitingUser" {
		s.running = false
		s.syncPlanToReportLocked(plan)
		s.mu.Unlock()
		if len(plan.Steps) > 0 && plan.Steps[0].LoopResult != nil {
			s.broadcast("agent.ask_user", map[string]any{
				"stage":    plan.Steps[0].StageName,
				"agent":    plan.Steps[0].AgentID,
				"question": plan.Steps[0].LoopResult.PendingQuestion,
				"options":  plan.Steps[0].LoopResult.PendingOptions,
			})
		}
		return plan, nil
	}
	s.running = true
	s.syncPlanToReportLocked(plan)
	s.mu.Unlock()

	s.broadcast("plan.created", map[string]any{
		"project":    plan.ProjectName,
		"brownfield": plan.IsBrownfield,
		"steps":      len(plan.Steps),
	})
	go s.runOrchestratorLoop(orch, plan, 0, "")
	return plan, nil
}

// handleOrchestrateResume resumes a paused DynamicOrchestrator step after ask_user or HumanGate.
func (s *Server) handleOrchestrateResume(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Answer   string `json:"answer"`
		Decision string `json:"decision"` // approve, request_changes, reject
		Comment  string `json:"comment"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.Lock()
	plan := s.activePlan
	if plan == nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no active orchestrator plan"})
		return
	}
	if s.running {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "orchestrator is already running"})
		return
	}
	agentsDir := s.agentsDir
	activeProjID := s.activeProjectID
	provName := s.defaultProvider
	idx := plan.ActiveStepIdx
	if idx < 0 || idx >= len(plan.Steps) {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no resumable step"})
		return
	}

	// Allow retrying a Failed step from scratch without losing previous completed steps
	if plan.Steps[idx].Status == "Failed" && strings.EqualFold(body.Decision, "retry") {
		plan.Steps[idx].Status = "Pending"
		plan.Steps[idx].LoopResult = nil
	}

	// Handle explicit human override for BMAD Definition Readiness (ADR-0025)
	ansLow := strings.ToLower(strings.TrimSpace(body.Answer))
	isReadinessOverride := strings.EqualFold(body.Decision, "override_readiness") ||
		(plan.Steps[idx].Status == "AwaitingUser" && (ansLow == "aprobar y continuar" || strings.HasPrefix(ansLow, "ya es suficiente")))
	if isReadinessOverride {
		next := applyReadinessOverride(plan, idx, strings.TrimSpace(body.Comment))
		if next < 0 {
			plan.Status = "Completed"
			s.syncPlanToReportLocked(plan)
			s.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"status": "completed", "override": true})
			return
		}
		idx = next
		plan.ActiveStepIdx = idx
		body.Answer = ""
	}

	// Record user answer / decision into _fenix/decisions.json for cross-model continuity
	if !isReadinessOverride && plan.Steps[idx].Status == "AwaitingUser" && strings.TrimSpace(body.Answer) != "" {
		q := ""
		if plan.Steps[idx].LoopResult != nil {
			q = plan.Steps[idx].LoopResult.PendingQuestion
		}
		_, _ = runtime.AppendDecision(plan.ProjectRoot, runtime.DecisionRecord{
			StageName: plan.Steps[idx].StageName,
			Type:      "ask_user",
			Question:  q,
			Decision:  strings.TrimSpace(body.Answer),
			Comment:   strings.TrimSpace(body.Comment),
		})
	}

	// Handle explicit orphan-recovery / handoff-loop-breaker actions from AwaitingUser
	if plan.Steps[idx].Status == "AwaitingUser" {
		ans := strings.ToLower(strings.TrimSpace(body.Answer))
		switch ans {
		case "avanzar al siguiente paso", "continuar al siguiente paso", "skip", "continuar sin handoff":
			plan.Steps[idx].Status = "Completed"
			next := -1
			for j := idx + 1; j < len(plan.Steps); j++ {
				if plan.Steps[j].Status != "Completed" {
					next = j
					break
				}
			}
			if next < 0 {
				plan.Status = "Completed"
				s.syncPlanToReportLocked(plan)
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, map[string]any{"status": "completed"})
				return
			}
			idx = next
			plan.ActiveStepIdx = idx
			body.Answer = ""
		case "reanudar este paso", "reintentar este paso", "refinar con product-analyst (siguiente ronda)":
			plan.Steps[idx].Status = "Pending"
			plan.Steps[idx].LoopResult = nil
			body.Answer = ""
		}
	}

	// Handle ExecutionGuard action approval if paused at AwaitingApproval
	if plan.Steps[idx].Status == "AwaitingApproval" {
		decLabel := "APPROVED"
		if strings.EqualFold(body.Decision, "reject") {
			decLabel = "DENIED"
			body.Answer = "Human DENIED the requested action/command. " + strings.TrimSpace(body.Comment) + " Continue without running that command or propose an alternative."
		} else {
			if strings.EqualFold(body.Decision, "approve_always") && plan.Steps[idx].LoopResult != nil {
				decLabel = "APPROVED_ALWAYS"
				if cmdPrefix := extractQuotedCommandBinary(plan.Steps[idx].LoopResult.Summary); cmdPrefix != "" {
					pol := s.loadProjectPermissions(activeProjID)
					exists := false
					for _, a := range pol.AllowedCommands {
						if strings.EqualFold(a, cmdPrefix) {
							exists = true
							break
						}
					}
					if !exists {
						pol.AllowedCommands = append(pol.AllowedCommands, cmdPrefix)
						if s.db != nil {
							if raw, err := json.Marshal(pol); err == nil {
								_ = s.db.SetSetting("permissions:"+activeProjID, string(raw))
							}
						}
					}
				}
			}
			body.Answer = "Human APPROVED the requested action/command. " + strings.TrimSpace(body.Comment) + " Proceed and continue your task."
		}
		_, _ = runtime.AppendDecision(plan.ProjectRoot, runtime.DecisionRecord{
			StageName: plan.Steps[idx].StageName,
			Type:      "execution_guard",
			Decision:  decLabel,
			Comment:   strings.TrimSpace(body.Comment),
		})
		plan.Steps[idx].Status = "Running"
	}

	// Handle HumanGate decision if paused at AwaitingGate
	if plan.Steps[idx].Status == "AwaitingGate" {
		gateStage := plan.Steps[idx].StageName
		gateDec := strings.ToLower(strings.TrimSpace(body.Decision))
		if gateDec == "" {
			gateDec = "approve"
		}
		_, _ = runtime.AppendDecision(plan.ProjectRoot, runtime.DecisionRecord{
			StageName: gateStage,
			Type:      "human_gate",
			Decision:  gateDec,
			Comment:   strings.TrimSpace(body.Comment),
		})
		switch gateDec {
		case "reject":
			plan.Steps[idx].Status = "Failed"
			plan.Status = "Rejected"
			s.syncPlanToReportLocked(plan)
			s.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"status": "rejected"})
			return
		case "request_changes":
			if strings.EqualFold(gateStage, "DefinitionAudit") {
				if reqIdx := findStepIdxByStage(plan.Steps, "Requirements"); reqIdx >= 0 {
					plan.DefinitionRound++
					plan.Steps[reqIdx].Goal += fmt.Sprintf("\n\n[Ronda %d — Cambios solicitados en DefinitionAudit]: %s", plan.DefinitionRound, strings.TrimSpace(body.Comment))
					plan.Steps[reqIdx].Status = "Pending"
					plan.Steps[reqIdx].LoopResult = nil
					plan.Steps[idx].Status = "Pending"
					plan.Steps[idx].LoopResult = nil
					plan.HandoffHistory = append(plan.HandoffHistory, runtime.HandoffRecord{
						FromStepIdx: idx,
						FromAgentID: plan.Steps[idx].AgentID,
						ToStepIdx:   reqIdx,
						ToAgentID:   plan.Steps[reqIdx].AgentID,
						Kind:        "return",
						Reason:      "Usuario solicitó otra ronda de refinamiento: " + strings.TrimSpace(body.Comment),
						Timestamp:   time.Now().UTC().Format(time.RFC3339),
					})
					idx = reqIdx
					plan.ActiveStepIdx = reqIdx
					break
				}
			}
			plan.Steps[idx].Goal += "\n\n[User requested changes]: " + body.Comment
			plan.Steps[idx].Status = "Pending"
			plan.Steps[idx].LoopResult = nil
		default:
			plan.Steps[idx].Status = "Completed"
			idx++
		}
	}

	prov, err := s.resolveProv(provName, "")
	if err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.running = true
	s.runStartedAt = time.Now().UTC()
	plan.Status = "Running"
	s.syncPlanToReportLocked(plan)
	s.mu.Unlock()

	orch := &runtime.DynamicOrchestrator{
		SystemAgentsDir: agentsDir,
		Provider:        prov,
		Policy:          s.loadProjectPermissions(activeProjID),
		Board:           s.resolveProjectBoard(activeProjID),
		MaxStepsPerRun:  100,
		ExecutionMode:   s.resolveExecutionMode(),
		OnOutputLine: func(stageName, line string) {
			s.logEventLocked("[%s] %s", stageName, line)
		},
		OnToolStep: func(stageName string, rec tools.ToolExecutionRecord) {
			s.mu.Lock()
			s.toolLog = append(s.toolLog, rec)
			if len(s.toolLog) > 200 {
				s.toolLog = s.toolLog[len(s.toolLog)-200:]
			}
			s.saveToolLogLocked()
			s.mu.Unlock()
			s.broadcast("tool.executed", map[string]any{
				"stage":          stageName,
				"agent":          rec.AgentID,
				"tool":           rec.Tool,
				"summary":        rec.Summary,
				"guard_decision": rec.GuardDecision,
				"success":        rec.Success,
				"exit_code":      rec.ExitCode,
			})
		},
	}

	go s.runOrchestratorLoop(orch, plan, idx, body.Answer)
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "resumed", "step_idx": idx})
}

func (s *Server) resolveExecutionMode() string {
	if env := strings.TrimSpace(os.Getenv("FENIX_EXECUTION_MODE")); env != "" {
		return env
	}
	if s.db != nil {
		if val, ok := s.db.GetSetting("execution_mode"); ok && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	return "native-stage"
}

// handleOrchestrateCancel gracefully cancels the currently executing orchestrator run (ADR-0026).
func (s *Server) handleOrchestrateCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	cancel := s.runCancel
	running := s.running
	s.mu.Unlock()
	if !running || cancel == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "no orchestrator run is currently active"})
		return
	}
	cancel()
	s.logEventLocked("orchestrator cancel requested by user")
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "cancelling"})
}

func (s *Server) runOrchestratorLoop(orch *runtime.DynamicOrchestrator, plan *runtime.OrchestratorPlan, startIdx int, initialAnswer string) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.runCancel = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.runCancel = nil
		s.running = false
		s.syncPlanToReportLocked(plan)
		s.mu.Unlock()
		s.logEventLocked("orchestrator loop finished: status=%s active_step_idx=%d", plan.Status, plan.ActiveStepIdx)
		s.broadcast("status.refresh", map[string]any{"status": plan.Status})
	}()

	answer := initialAnswer
	for i := startIdx; i < len(plan.Steps); {
		if ctx.Err() != nil {
			step := &plan.Steps[i]
			msg := fmt.Sprintf("Ejecución pausada por el usuario en [%d] %s (%s). Puedes reanudar cuando quieras usando _fenix/ROADMAP.md y _fenix/handoff-context.md.", i, step.StageName, step.AgentID)
			step.Status = "AwaitingUser"
			if step.LoopResult == nil {
				step.LoopResult = &runtime.AgentLoopResult{AgentID: step.AgentID, AgentName: step.AgentName}
			}
			step.LoopResult.Status = runtime.AgentStatusAwaitingUser
			step.LoopResult.PendingQuestion = msg
			step.LoopResult.PendingOptions = []string{"Reanudar este paso", "Avanzar al siguiente paso"}
			step.LoopResult.Summary = msg
			plan.Status = "AwaitingUser"
			s.logEventLocked("orchestrator paused by user at [%d] %s", i, step.StageName)
			return
		}
		step := &plan.Steps[i]
		s.logEventLocked("stage started: [%d] %s (%s)", i, step.StageName, step.AgentID)
		s.broadcast("stage.started", map[string]any{"stage": step.StageName})
		s.broadcast("processor.started", map[string]any{"stage": step.StageName, "processor": step.StageName + "Agent", "agent": step.AgentID})

		res, err := orch.ExecuteStep(ctx, plan, i, answer)
		answer = ""

		if err != nil || (res != nil && res.Status == runtime.AgentStatusFailed && ctx.Err() != nil) {
			if ctx.Err() != nil {
				msg := fmt.Sprintf("Ejecución pausada por el usuario en [%d] %s (%s). Puedes reanudar cuando quieras usando _fenix/ROADMAP.md y _fenix/handoff-context.md.", i, step.StageName, step.AgentID)
				step.Status = "AwaitingUser"
				if step.LoopResult == nil {
					step.LoopResult = &runtime.AgentLoopResult{AgentID: step.AgentID, AgentName: step.AgentName}
				}
				step.LoopResult.Status = runtime.AgentStatusAwaitingUser
				step.LoopResult.PendingQuestion = msg
				step.LoopResult.PendingOptions = []string{"Reanudar este paso", "Avanzar al siguiente paso"}
				step.LoopResult.Summary = msg
				step.LoopResult.Error = ""
				plan.Status = "AwaitingUser"
				s.mu.Lock()
				s.syncPlanToReportLocked(plan)
				s.mu.Unlock()
				s.logEventLocked("orchestrator paused by user during [%d] %s", i, step.StageName)
				s.broadcast("agent.ask_user", map[string]any{
					"stage":    step.StageName,
					"agent":    step.AgentID,
					"question": msg,
					"options":  step.LoopResult.PendingOptions,
				})
				return
			}
			plan.Status = "Failed"
			s.mu.Lock()
			s.syncPlanToReportLocked(plan)
			s.mu.Unlock()
			s.logEventLocked("stage failed: [%d] %s (%s) err=%v", i, step.StageName, step.AgentID, err)
			s.broadcast("stage.failed", map[string]any{"stage": step.StageName, "error": err.Error()})
			return
		}

		s.mu.Lock()
		s.syncPlanToReportLocked(plan)
		s.mu.Unlock()

		switch res.Status {
		case runtime.AgentStatusAwaitingUser:
			s.logEventLocked("stage awaiting user: [%d] %s (%s) question=%s", i, step.StageName, step.AgentID, res.PendingQuestion)
			s.broadcast("agent.ask_user", map[string]any{
				"stage":    step.StageName,
				"agent":    step.AgentID,
				"question": res.PendingQuestion,
				"options":  res.PendingOptions,
			})
			return
		case runtime.AgentStatusAwaitingApproval:
			s.logEventLocked("stage awaiting approval: [%d] %s (%s)", i, step.StageName, step.AgentID)
			s.broadcast("gate.suspended", map[string]any{"stage": step.StageName, "gate": "ExecutionGuardApproval"})
			return
		case runtime.AgentStatusHandedOff:
			s.logEventLocked("stage handed off: [%d] %s (%s) -> %s (active_step_idx=%d) reason=%s", i, step.StageName, step.AgentID, res.HandoffTarget, plan.ActiveStepIdx, res.HandoffReason)
			s.broadcast("agent.handoff", map[string]any{
				"from":   step.AgentID,
				"to":     res.HandoffTarget,
				"reason": res.HandoffReason,
			})
			if plan.ActiveStepIdx != i {
				i = plan.ActiveStepIdx
				continue
			}
			i++
		case runtime.AgentStatusCompleted:
			// ADR-0025: Deterministic BMAD Definition Readiness evaluation after Requirements.
			if strings.EqualFold(step.StageName, "Requirements") && plan.RigorProfile != nil && !plan.DefinitionHumanOverride {
				round := plan.DefinitionRound
				if round <= 0 {
					round = 1
					plan.DefinitionRound = 1
				}
				rep := readiness.EvaluateDefinitionDocs(plan.ProjectRoot, *plan.RigorProfile, round, "", false, false)
				plan.Readiness = rep
				if !readiness.ReadyForIndependentReview(rep, *plan.RigorProfile) {
					gaps := rep.GapSummaryExcludingDEF08()
					if len(gaps) == 0 {
						gaps = rep.GapSummary
					}
					plan.DefinitionRound = round + 1
					msg := fmt.Sprintf(
						"Definition Readiness aún no alcanza el umbral del track %s (ronda %d: %d%% / %d%% requerido, %d vacíos CRITICAL). Brechas detectadas:\n- %s\n\n¿Deseas refinar en la ronda %d con product-analyst o aprobar e iniciar con lo definido?",
						plan.RigorProfile.Track, round, rep.Score, rep.Threshold, rep.CriticalGaps,
						strings.Join(gaps, "\n- "), plan.DefinitionRound,
					)
					step.Goal += fmt.Sprintf("\n\n[Ronda %d — Brechas DEF-01..DEF-07 pendientes]:\n- %s", plan.DefinitionRound, strings.Join(gaps, "\n- "))
					step.Status = "AwaitingUser"
					plan.Status = "AwaitingUser"
					if step.LoopResult == nil {
						step.LoopResult = &runtime.AgentLoopResult{AgentID: step.AgentID, AgentName: step.AgentName}
					}
					step.LoopResult.Status = runtime.AgentStatusAwaitingUser
					step.LoopResult.PendingQuestion = msg
					step.LoopResult.PendingOptions = []string{"Refinar con product-analyst (siguiente ronda)", "Aprobar y continuar"}
					step.LoopResult.Summary = msg
					s.mu.Lock()
					s.syncPlanToReportLocked(plan)
					s.mu.Unlock()
					s.logEventLocked("definition readiness paused: [%d] %s round=%d score=%d%%/%d%% gaps=%d", i, step.StageName, round, rep.Score, rep.Threshold, len(gaps))
					s.broadcast("agent.ask_user", map[string]any{
						"stage":    step.StageName,
						"agent":    step.AgentID,
						"question": msg,
						"options":  step.LoopResult.PendingOptions,
					})
					return
				}
				s.mu.Lock()
				s.syncPlanToReportLocked(plan)
				s.mu.Unlock()
			}

			// ADR-0025 (DEF-08): Independent DefinitionAudit verdict by solution-architect.
			if strings.EqualFold(step.StageName, "DefinitionAudit") && plan.RigorProfile != nil && !plan.DefinitionHumanOverride {
				round := plan.DefinitionRound
				if round <= 0 {
					round = 1
					plan.DefinitionRound = 1
				}
				auditPassed := runtime.ParseDefinitionAuditVerdict(res.Summary)
				rep := readiness.EvaluateDefinitionDocs(plan.ProjectRoot, *plan.RigorProfile, round, step.AgentID, auditPassed, false)
				plan.Readiness = rep
				if !auditPassed || !rep.Passed {
					reqIdx := findStepIdxByStage(plan.Steps, "Requirements")
					reason := strings.TrimSpace(res.Summary)
					if reason == "" {
						reason = "Revisión independiente de definición no aprobada (DEF-08)"
					}
					if reqIdx >= 0 {
						plan.DefinitionRound = round + 1
						plan.HandoffHistory = append(plan.HandoffHistory, runtime.HandoffRecord{
							FromStepIdx: i,
							FromAgentID: step.AgentID,
							ToStepIdx:   reqIdx,
							ToAgentID:   plan.Steps[reqIdx].AgentID,
							Kind:        "return",
							Reason:      reason,
							Timestamp:   time.Now().UTC().Format(time.RFC3339),
						})
						reqStep := &plan.Steps[reqIdx]
						msg := fmt.Sprintf(
							"Auditoría independiente (DEF-08 por %s) devolvió la definición en la ronda %d (%d%% / %d%%).\nObservaciones: %s\n\n¿Deseas refinar con product-analyst en la ronda %d o aprobar e iniciar con lo definido?",
							step.AgentID, round, rep.Score, rep.Threshold, reason, plan.DefinitionRound,
						)
						if len(rep.GapSummary) > 0 {
							msg += "\n\nBrechas:\n- " + strings.Join(rep.GapSummary, "\n- ")
						}
						reqStep.Goal += fmt.Sprintf("\n\n[Ronda %d — Hallazgos de auditoría independiente (%s)]: %s", plan.DefinitionRound, step.AgentID, reason)
						reqStep.Status = "AwaitingUser"
						if reqStep.LoopResult == nil {
							reqStep.LoopResult = &runtime.AgentLoopResult{AgentID: reqStep.AgentID, AgentName: reqStep.AgentName}
						}
						reqStep.LoopResult.Status = runtime.AgentStatusAwaitingUser
						reqStep.LoopResult.PendingQuestion = msg
						reqStep.LoopResult.PendingOptions = []string{"Refinar con product-analyst (siguiente ronda)", "Aprobar y continuar"}
						reqStep.LoopResult.Summary = msg
						step.Status = "Pending"
						step.LoopResult = nil
						plan.ActiveStepIdx = reqIdx
						plan.Status = "AwaitingUser"
						s.mu.Lock()
						s.syncPlanToReportLocked(plan)
						s.mu.Unlock()
						s.logEventLocked("definition audit returned to Requirements: round=%d score=%d%%/%d%%", round, rep.Score, rep.Threshold)
						s.broadcast("agent.handoff", map[string]any{
							"from":   step.AgentID,
							"to":     reqStep.AgentID,
							"reason": reason,
						})
						s.broadcast("agent.ask_user", map[string]any{
							"stage":    reqStep.StageName,
							"agent":    reqStep.AgentID,
							"question": msg,
							"options":  reqStep.LoopResult.PendingOptions,
						})
						return
					}
				}
				s.mu.Lock()
				s.syncPlanToReportLocked(plan)
				s.mu.Unlock()
			}

			if step.Status == "AwaitingGate" {
				s.logEventLocked("stage awaiting human gate: [%d] %s (%s)", i, step.StageName, step.AgentID)
				s.broadcast("gate.suspended", map[string]any{"stage": step.StageName, "gate": "HumanApproval"})
				return
			}
			s.logEventLocked("stage completed: [%d] %s (%s)", i, step.StageName, step.AgentID)
			s.broadcast("stage.completed", map[string]any{"stage": step.StageName})
			// If this step was invoked via a forward handoff (e.g. Architecture -> DevOps), return to the caller step!
			if step.ReturnToStepIdx != nil {
				retIdx := *step.ReturnToStepIdx
				step.ReturnToStepIdx = nil
				if retIdx >= 0 && retIdx < len(plan.Steps) {
					retReason := "Sub-task completed; returning control to " + plan.Steps[retIdx].StageName
					plan.HandoffHistory = append(plan.HandoffHistory, runtime.HandoffRecord{
						FromStepIdx: i,
						FromAgentID: step.AgentID,
						ToStepIdx:   retIdx,
						ToAgentID:   plan.Steps[retIdx].AgentID,
						Kind:        "return",
						Reason:      retReason,
						Timestamp:   time.Now().UTC().Format(time.RFC3339),
					})
					plan.Steps[retIdx].Goal += fmt.Sprintf("\n\n[Returned from %s (%s)]: %s", step.AgentID, step.StageName, res.Summary)
					plan.Steps[retIdx].Status = "Pending"
					plan.Steps[retIdx].LoopResult = nil
					step.Status = "Pending" // DevOps will still run its normal final Deployment step later
					plan.ActiveStepIdx = retIdx
					s.logEventLocked("auto-return: [%d] %s (%s) -> [%d] %s (%s)", i, step.StageName, step.AgentID, retIdx, plan.Steps[retIdx].StageName, plan.Steps[retIdx].AgentID)
					s.broadcast("agent.handoff", map[string]any{
						"from":   step.AgentID,
						"to":     plan.Steps[retIdx].AgentID,
						"reason": retReason,
					})
					i = retIdx
					continue
				}
			}
			i++
		default:
			plan.Status = "Failed"
			s.mu.Lock()
			s.syncPlanToReportLocked(plan)
			s.mu.Unlock()
			s.logEventLocked("stage failed: [%d] %s (%s) status=%s err=%s", i, step.StageName, step.AgentID, res.Status, res.Error)
			s.broadcast("stage.failed", map[string]any{"stage": step.StageName, "error": res.Error})
			return
		}
	}

	plan.Status = "Completed"
	s.logEventLocked("workflow completed: %s", plan.ProjectName)
	s.broadcast("workflow.completed", map[string]any{"project": plan.ProjectName})
}

func (s *Server) syncPlanToReportLocked(plan *runtime.OrchestratorPlan) {
	if plan == nil {
		return
	}
	rep := &runtime.WorkflowRunReport{
		WorkflowName: plan.ProjectName + " (Autogestionado)",
		Status:       plan.Status,
		Stages:       make([]runtime.StageExecutionRecord, 0, len(plan.Steps)),
	}
	for _, st := range plan.Steps {
		status := st.Status
		if status == "AwaitingGate" || status == "AwaitingUser" || status == "AwaitingApproval" {
			status = "Suspended"
		}
		if st.Status == "AwaitingGate" || st.Status == "AwaitingApproval" {
			gateName := "HumanApproval"
			if st.Status == "AwaitingApproval" {
				gateName = "ExecutionGuardApproval"
			}
			rep.Status = "Suspended"
			rep.PendingGate = &runtime.PendingGateInfo{
				StageName: st.StageName,
				GateName:  gateName,
				Approvers: []string{"TechLead"},
			}
		}
		proc := runtime.ProcessorExecutionRecord{
			ProcessorName: st.StageName + "Agent",
			AgentID:       st.AgentID,
			Status:        status,
		}
		if st.LoopResult != nil {
			proc.Validations = st.LoopResult.Validations
			proc.Error = st.LoopResult.Error
		}
		rep.Stages = append(rep.Stages, runtime.StageExecutionRecord{
			StageName:  st.StageName,
			Status:     status,
			Processors: []runtime.ProcessorExecutionRecord{proc},
		})
	}
	s.lastReport = rep
	s.saveActivePlanLocked(plan)
	s.saveToolLogLocked()
	if decisions, err := runtime.LoadDecisions(plan.ProjectRoot); err == nil {
		_, _ = runtime.WriteContinuityArtifacts(plan, plan.ActiveStepIdx, decisions)
	}
}

func (s *Server) saveActivePlanLocked(plan *runtime.OrchestratorPlan) {
	if plan == nil || s.artifactsDir == "" {
		return
	}
	_ = os.MkdirAll(s.artifactsDir, 0o755)
	if raw, err := json.MarshalIndent(plan, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(s.artifactsDir, "orchestrator-plan.json"), raw, 0o644)
	}
}

func (s *Server) saveToolLogLocked() {
	if s.artifactsDir == "" {
		return
	}
	_ = os.MkdirAll(s.artifactsDir, 0o755)
	if raw, err := json.MarshalIndent(s.toolLog, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(s.artifactsDir, "tool-log.json"), raw, 0o644)
	}
}

func stripUTF8BOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

func (s *Server) logEventLocked(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("%s %s\n", time.Now().UTC().Format(time.RFC3339), msg)
	log.Printf("[fenix] %s", msg)
	if s.artifactsDir == "" {
		return
	}
	logDir := filepath.Dir(s.artifactsDir)
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(logDir, "fenix.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

func (s *Server) loadExistingPlan() {
	if raw, err := os.ReadFile(filepath.Join(s.artifactsDir, "tool-log.json")); err == nil {
		var logs []tools.ToolExecutionRecord
		if json.Unmarshal(stripUTF8BOM(raw), &logs) == nil {
			s.mu.Lock()
			s.toolLog = logs
			s.mu.Unlock()
		}
	}
	raw, err := os.ReadFile(filepath.Join(s.artifactsDir, "orchestrator-plan.json"))
	if err != nil {
		return
	}
	var plan runtime.OrchestratorPlan
	if json.Unmarshal(stripUTF8BOM(raw), &plan) == nil && len(plan.Steps) > 0 {
		recovered := false
		if plan.Status == "Running" {
			recovered = true
		}
		for i := range plan.Steps {
			if plan.Steps[i].Status == "Running" {
				plan.Steps[i].Status = "Pending"
				recovered = true
			}
		}
		if recovered {
			idx := plan.ActiveStepIdx
			if idx < 0 || idx >= len(plan.Steps) {
				idx = 0
				plan.ActiveStepIdx = 0
			}
			st := &plan.Steps[idx]
			msg := fmt.Sprintf("El proceso anterior de Fénix se detuvo mientras el plan estaba en ejecución (paso %d: %s / %s). ¿Deseas reanudar este paso o avanzar al siguiente?", idx, st.StageName, st.AgentID)
			st.Status = "AwaitingUser"
			if st.LoopResult == nil {
				st.LoopResult = &runtime.AgentLoopResult{
					AgentID:   st.AgentID,
					AgentName: st.AgentName,
				}
			}
			st.LoopResult.Status = runtime.AgentStatusAwaitingUser
			st.LoopResult.PendingQuestion = msg
			st.LoopResult.PendingOptions = []string{"Reanudar este paso", "Avanzar al siguiente paso"}
			st.LoopResult.Summary = msg
			plan.Status = "AwaitingUser"
		}
		s.mu.Lock()
		s.activePlan = &plan
		s.lastPreflight = plan.Preflight
		s.syncPlanToReportLocked(&plan)
		s.mu.Unlock()
		if recovered {
			s.logEventLocked("recovered orphaned Running plan %q -> AwaitingUser at step [%d] %s", plan.ProjectName, plan.ActiveStepIdx, plan.Steps[plan.ActiveStepIdx].StageName)
		}
	}
}

func (s *Server) loadProjectBoardConfig(projectID string) boards.Config {
	cfg := boards.Config{Provider: "azuredevops"}
	if s.db == nil || projectID == "" {
		return cfg
	}
	if raw, ok := s.db.GetSetting("board:" + projectID); ok && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return cfg
}

func (s *Server) sanitizedBoardConfig(projectID string) map[string]any {
	cfg := s.loadProjectBoardConfig(projectID)
	hasPAT := strings.TrimSpace(cfg.PAT) != "" || strings.TrimSpace(os.Getenv("FENIX_AZDO_PAT")) != ""
	return map[string]any{
		"provider":         cfg.Provider,
		"organization_url": cfg.OrganizationURL,
		"project":          cfg.Project,
		"repository":       cfg.Repository,
		"enabled":          cfg.Enabled,
		"has_pat":          hasPAT,
	}
}

func (s *Server) resolveProjectBoard(projectID string) boards.BoardProvider {
	cfg := s.loadProjectBoardConfig(projectID)
	if !cfg.Enabled {
		return nil
	}
	cli, err := azuredevops.NewClient(cfg)
	if err != nil {
		return nil
	}
	return cli
}

func (s *Server) handleAzureDevOpsConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body boards.Config
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.RLock()
	activeProjID := s.activeProjectID
	s.mu.RUnlock()

	existing := s.loadProjectBoardConfig(activeProjID)
	body.Provider = "azuredevops"
	if strings.TrimSpace(body.PAT) == "" {
		body.PAT = existing.PAT
	}
	if s.db != nil && activeProjID != "" {
		if raw, err := json.Marshal(body); err == nil {
			_ = s.db.SetSetting("board:"+activeProjID, string(raw))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "saved",
		"board_config": s.sanitizedBoardConfig(activeProjID),
	})
}

func (s *Server) handleAzureDevOpsTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body boards.Config
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.RLock()
	activeProjID := s.activeProjectID
	s.mu.RUnlock()

	existing := s.loadProjectBoardConfig(activeProjID)
	if strings.TrimSpace(body.OrganizationURL) == "" {
		body.OrganizationURL = existing.OrganizationURL
	}
	if strings.TrimSpace(body.Project) == "" {
		body.Project = existing.Project
	}
	if strings.TrimSpace(body.Repository) == "" {
		body.Repository = existing.Repository
	}
	if strings.TrimSpace(body.PAT) == "" {
		body.PAT = existing.PAT
	}
	cli, err := azuredevops.NewClient(body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := cli.ValidateConnection(r.Context()); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "connected", "message": "Conexión verificada con Azure DevOps"})
}

func findStepIdxByStage(steps []runtime.OrchestratorPlanStep, stageName string) int {
	for i := range steps {
		if strings.EqualFold(steps[i].StageName, stageName) {
			return i
		}
	}
	return -1
}

// applyReadinessOverride marks Requirements/DefinitionAudit as accepted via explicit human override,
// logs the accepted risk into _fenix/decisions.json, and returns the next step index to execute.
func applyReadinessOverride(plan *runtime.OrchestratorPlan, currentIdx int, comment string) int {
	stageName := plan.Steps[currentIdx].StageName
	plan.DefinitionHumanOverride = true
	if plan.RigorProfile != nil {
		round := plan.DefinitionRound
		if round <= 0 {
			round = 1
		}
		plan.Readiness = readiness.EvaluateDefinitionDocs(plan.ProjectRoot, *plan.RigorProfile, round, "", false, true)
	}
	note := strings.TrimSpace(comment)
	if note == "" {
		if plan.Readiness != nil && len(plan.Readiness.GapSummary) > 0 {
			note = "Riesgos abiertos aceptados: " + strings.Join(plan.Readiness.GapSummary, "; ")
		} else {
			note = "Usuario aprobó avanzar con la definición actual."
		}
	}
	_, _ = runtime.AppendDecision(plan.ProjectRoot, runtime.DecisionRecord{
		StageName: stageName,
		Type:      "override",
		Decision:  "READINESS_OVERRIDE",
		Comment:   note,
	})
	plan.Steps[currentIdx].Status = "Completed"
	if auditIdx := findStepIdxByStage(plan.Steps, "DefinitionAudit"); auditIdx >= 0 {
		plan.Steps[auditIdx].Status = "Completed"
	}
	if reqIdx := findStepIdxByStage(plan.Steps, "Requirements"); reqIdx >= 0 {
		plan.Steps[reqIdx].Status = "Completed"
	}
	for j := 0; j < len(plan.Steps); j++ {
		if plan.Steps[j].Status != "Completed" {
			return j
		}
	}
	return -1
}

func extractQuotedCommandBinary(summary string) string {
	// Parses e.g. `Action requires human approval (SEC-POLICY-SHELL-CMD): command "az --version" is outside...`
	marker := `command "`
	idx := strings.Index(summary, marker)
	if idx < 0 {
		return ""
	}
	rest := summary[idx+len(marker):]
	end := strings.Index(rest, `"`)
	if end <= 0 {
		return ""
	}
	cmd := strings.TrimSpace(rest[:end])
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}
