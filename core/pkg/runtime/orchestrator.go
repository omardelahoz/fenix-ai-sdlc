package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/boards"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/brownfield"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/envcheck"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/readiness"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/tools"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/validators"
)

// OrchestrateRequest describes a Greenfield or Brownfield goal handed to the Dynamic Orchestrator.
type OrchestrateRequest struct {
	ProjectName     string   `json:"project_name"`
	ProjectRoot     string   `json:"project_root"`
	RequestType     string   `json:"request_type"` // feature, bug, improvement, refactor, greenfield
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	RequestedStacks []string `json:"requested_stacks,omitempty"`
	CreateGitBranch bool     `json:"create_git_branch,omitempty"`
}

// OrchestratorPlanStep represents one dynamically scheduled specialist agent in the adaptive plan.
type OrchestratorPlanStep struct {
	Order             int              `json:"order"`
	StageName         string           `json:"stage_name"`
	AgentID           string           `json:"agent_id"`
	AgentName         string           `json:"agent_name"`
	Goal              string           `json:"goal"`
	RequiresHumanGate bool             `json:"requires_human_gate,omitempty"`
	ReturnToStepIdx   *int             `json:"return_to_step_idx,omitempty"`
	LastProvider      string           `json:"last_provider,omitempty"`
	UpdatedAt         string           `json:"updated_at,omitempty"`
	Status            string           `json:"status"` // Pending, Running, Completed, AwaitingUser, AwaitingGate, HandedOff, Failed
	LoopResult        *AgentLoopResult `json:"loop_result,omitempty"`
}

// HandoffRecord tracks an agent-to-agent handoff, automatic return, or blocked loop event for auditing and graph visualization.
type HandoffRecord struct {
	FromStepIdx int    `json:"from_step_idx"`
	FromAgentID string `json:"from_agent_id"`
	ToStepIdx   int    `json:"to_step_idx"`
	ToAgentID   string `json:"to_agent_id"`
	Kind        string `json:"kind,omitempty"` // handoff, return, blocked_self, blocked_cycle
	Reason      string `json:"reason,omitempty"`
	Timestamp   string `json:"timestamp,omitempty"`
}

const (
	defaultMaxTotalHandoffs = 6
	defaultMaxSameHandoff   = 1
)

// OrchestratorPlan is the adaptive, non-template execution plan synthesized for a project & request.
type OrchestratorPlan struct {
	ProjectName             string                     `json:"project_name"`
	ProjectRoot             string                     `json:"project_root"`
	IsBrownfield            bool                       `json:"is_brownfield"`
	WorkingBranch           string                     `json:"working_branch,omitempty"`
	DetectedStacks          []string                   `json:"detected_stacks,omitempty"`
	RequestedStacks         []string                   `json:"requested_stacks,omitempty"`
	Preflight               *envcheck.PreflightReport  `json:"preflight"`
	RigorProfile            *readiness.RigorProfile    `json:"rigor_profile,omitempty"`
	Readiness               *readiness.ReadinessReport `json:"readiness,omitempty"`
	DefinitionRound         int                        `json:"definition_round,omitempty"`
	DefinitionHumanOverride bool                       `json:"definition_human_override,omitempty"`
	Steps                   []OrchestratorPlanStep     `json:"steps"`
	ActiveStepIdx           int                        `json:"active_step_idx"`
	ExecutionMode           string                     `json:"execution_mode,omitempty"` // native-stage or react-json
	HandoffHistory          []HandoffRecord            `json:"handoff_history,omitempty"`
	Status                  string                     `json:"status"`
}

// DynamicOrchestrator replaces static workflow templates with an adaptive, self-verifying SDLC planner (ADR-0023).
type DynamicOrchestrator struct {
	SystemAgentsDir string
	Provider        contracts.AIProvider
	Policy          security.PermissionPolicy
	EnvProbe        envcheck.ProbeFunc
	Board           boards.BoardProvider
	MaxStepsPerRun  int
	MaxHandoffs     int
	ExecutionMode   string // "native-stage" or "react-json"
	NativeExec      StageCommandExecutor
	OnOutputLine    func(stageName, line string)
	OnToolStep      func(stageName string, rec tools.ToolExecutionRecord)
}

// SynthesizePlan inspects the repo (Greenfield vs Brownfield), local environment, and active agents
// to build a tailored execution plan with only the required specialists.
func (o *DynamicOrchestrator) SynthesizePlan(ctx context.Context, req OrchestrateRequest) (*OrchestratorPlan, error) {
	if strings.TrimSpace(req.ProjectRoot) == "" {
		return nil, fmt.Errorf("project_root is required")
	}
	absRoot, err := filepath.Abs(filepath.Clean(req.ProjectRoot))
	if err != nil {
		return nil, err
	}

	repoCtx, _ := brownfield.ScanRepository(absRoot)
	isBF := repoCtx != nil && repoCtx.IsBrownfield
	var detectedStacks []string
	if repoCtx != nil {
		detectedStacks = repoCtx.Stacks
	}

	combinedStacks := append([]string{}, detectedStacks...)
	combinedStacks = append(combinedStacks, req.RequestedStacks...)
	if req.Description != "" {
		combinedStacks = append(combinedStacks, req.Description)
	}
	preflight := envcheck.RunPreflightWithProbe(ctx, combinedStacks, o.EnvProbe)

	projAgentsDir := filepath.Join(absRoot, ".fenix", "agents")
	allAgents, _ := agents.LoadLayeredAgents(o.SystemAgentsDir, projAgentsDir)
	enabledAgents := filterEnabledAgents(allAgents)

	rigor := readiness.ClassifyRigor(readiness.RigorInput{
		IsBrownfield: isBF,
		RequestType:  req.RequestType,
		Title:        req.Title,
		Description:  req.Description,
	})

	plan := &OrchestratorPlan{
		ProjectName:     req.ProjectName,
		ProjectRoot:     absRoot,
		IsBrownfield:    isBF,
		DetectedStacks:  detectedStacks,
		RequestedStacks: req.RequestedStacks,
		Preflight:       preflight,
		RigorProfile:    &rigor,
		DefinitionRound: 1,
		Status:          "Planned",
	}

	if isBF && req.CreateGitBranch && repoCtx != nil && repoCtx.IsGitRepo {
		slug := strings.ToLower(strings.TrimSpace(req.Title))
		slug = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			return '-'
		}, slug)
		slug = strings.Trim(slug, "-")
		if slug == "" {
			slug = "update"
		}
		plan.WorkingBranch = "feat/" + slug
	}

	lowDesc := strings.ToLower(req.Title + " " + req.Description + " " + strings.Join(req.RequestedStacks, " "))
	isBugOrRefactor := strings.EqualFold(req.RequestType, "bug") || strings.EqualFold(req.RequestType, "refactor")

	addStep := func(stageName, preferredAgentOrRole, goal string, gate bool) {
		ag := matchEnabledAgent(enabledAgents, preferredAgentOrRole)
		if ag == nil {
			return
		}
		plan.Steps = append(plan.Steps, OrchestratorPlanStep{
			Order:             len(plan.Steps) + 1,
			StageName:         stageName,
			AgentID:           ag.ID,
			AgentName:         ag.Name,
			Goal:              goal,
			RequiresHumanGate: gate,
			Status:            "Pending",
		})
	}

	if isBF && isBugOrRefactor {
		// Brownfield targeted cycle: skip full greenfield discovery, focus on impact -> fix -> QA -> review -> delivery
		addStep("Analysis", "solution-architect", fmt.Sprintf("Inspect existing repository and identify exact files to modify for: %s", req.Title), false)
		addStep("Implementation", "backend-developer", fmt.Sprintf("Implement the requested change in the existing stack (%s) and add regression tests.", strings.Join(detectedStacks, ", ")), false)
		if needsFrontendOrUI(lowDesc, detectedStacks) {
			addStep("Frontend", "frontend-developer", "Update UI components and frontend tests matching the existing project stack.", false)
		}
		addStep("Testing", "qa-engineer", "Run the repository's real test suite and verify zero regressions.", false)
		addStep("Review", "code-reviewer", "Audit git diff, security policies, and code quality.", true)
		addStep("Deployment", "devops-engineer", "Verify build packaging and prepare PR summary.", false)
	} else {
		// Full adaptive SDLC cycle (Greenfield or major Brownfield feature)
		addStep("Requirements", "product-analyst", fmt.Sprintf("BMAD iterative discovery & definition for %s (%s) — Rigor Track: %s (threshold %d%%, open rounds). Analyze existing context and user answers, write/update docs/product-requirements.md and docs/backlog-epics-stories.md covering DEF-01..DEF-07 (problem/objective/actors, explicit IN/OUT scope, business rules & edge cases, verifiable Given/When/Then acceptance criteria, NFRs & integrations, confirmed stack/platform without TBD placeholders). Never self-approve. If ANY material ambiguity or missing decision remains, ask ALL concrete questions needed (no artificial question cap; group logically with options and trade-offs) via ask_user until the definition is clear or the human explicitly approves to proceed (and confirm Azure DevOps Board sync if applicable).", req.ProjectName, req.Title, rigor.Track, rigor.Threshold), false)
		if rigor.RequireIndependentReview {
			addStep("DefinitionAudit", "solution-architect", fmt.Sprintf("Independent Definition Readiness Audit (Policy #18 / DEF-08 separation of duties) for %s. Review docs/product-requirements.md, docs/backlog-epics-stories.md, and _fenix/decisions.json against DEF-01..DEF-07. Do NOT rewrite product docs; evaluate completeness, contradictions, edge cases, NFRs, and testability. Start your final summary explicitly with 'VERDICT: PASS' (only if ready for Architecture) or 'VERDICT: FAIL' followed by concrete gaps.", req.ProjectName), true)
		}
		addStep("Architecture", "solution-architect", "Design the system architecture, APIs, and data boundaries strictly honoring the user's chosen stack and host Environment Preflight.", true)

		if needsDatabase(lowDesc, !isBF) {
			addStep("Database", "database-expert", "Design and write real schema/migrations and database configuration honoring the chosen DB engine.", false)
		}
		if needsFrontendOrUI(lowDesc, detectedStacks) || !isBF {
			addStep("UIUX", "ui-ux-designer", "Design screens, flows, and accessible UI specifications for the target platform (Web/Mobile/Desktop).", false)
		}

		addStep("Backend", "backend-developer", "Implement real backend modules, endpoints, and unit tests in the approved stack inside the project directory.", false)

		if needsMobile(lowDesc) {
			if mob := matchEnabledAgent(enabledAgents, "mobile"); mob != nil {
				addStep("Mobile", mob.ID, "Implement the mobile application screens, state, and tests in the approved mobile stack.", false)
			} else {
				addStep("Frontend", "frontend-developer", "Implement the client/mobile interface and tests in the approved stack.", false)
			}
		} else if needsFrontendOrUI(lowDesc, detectedStacks) || !isBF {
			addStep("Frontend", "frontend-developer", "Implement the frontend application and UI tests in the approved stack.", false)
		}

		addStep("Testing", "qa-engineer", "Run real build and automated test suites via run_command; verify coverage and report or hand off any failures.", false)
		addStep("Review", "code-reviewer", "Audit security, clean code, SOLID, and real test evidence across all modified files.", true)
		addStep("Deployment", "devops-engineer", "Prepare build/container configuration, release notes, and PR readiness.", false)
	}

	// Deterministic Missing-File Guard: if the user explicitly referenced a filename that does not exist
	// in the workspace (e.g. "MochilaApp-FENIX.md"), pause immediately in AwaitingUser before any agent runs.
	if len(plan.Steps) > 0 {
		if missing, available := DetectMissingReferencedFiles(absRoot, req.Title+"\n"+req.Description); len(missing) > 0 {
			opts := append([]string{}, available...)
			opts = append(opts, "Continuar sin ese archivo")
			availText := "ninguno en la raíz"
			if len(available) > 0 {
				availText = strings.Join(available, ", ")
			}
			q := fmt.Sprintf("Mencionaste %s, pero no existe en %s. Archivos encontrados: %s. ¿Cuál archivo debo usar o prefieres continuar sin él?",
				strings.Join(missing, ", "), absRoot, availText)
			plan.Steps[0].Status = "AwaitingUser"
			plan.Steps[0].LoopResult = &AgentLoopResult{
				AgentID:         plan.Steps[0].AgentID,
				AgentName:       plan.Steps[0].AgentName,
				Status:          AgentStatusAwaitingUser,
				PendingQuestion: q,
				PendingOptions:  opts,
				Summary:         q,
			}
			plan.Status = "AwaitingUser"
		}
	}

	return plan, nil
}

var reReferencedFile = regexp.MustCompile(`\b([A-Za-z0-9_.-]+\.(?:md|txt|json|yaml|yml|fdl|wdl|sql|cs|go|ts|tsx|js|py|dart|xml|xaml|html|pdf|docx))\b`)

// DetectMissingReferencedFiles checks whether filenames explicitly mentioned in text exist in projectRoot.
func DetectMissingReferencedFiles(projectRoot, text string) (missing []string, available []string) {
	matches := reReferencedFile.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil, nil
	}

	// Index existing files up to depth 2 (excluding internal dirs)
	existingByLower := make(map[string]bool)
	entries, _ := os.ReadDir(projectRoot)
	for _, e := range entries {
		name := e.Name()
		if name == ".git" || name == "node_modules" || name == "_fenix" || name == ".fenix" {
			continue
		}
		if !e.IsDir() {
			existingByLower[strings.ToLower(name)] = true
			if len(available) < 8 {
				available = append(available, name)
			}
		} else {
			subEntries, _ := os.ReadDir(filepath.Join(projectRoot, name))
			for _, se := range subEntries {
				if !se.IsDir() {
					existingByLower[strings.ToLower(se.Name())] = true
					existingByLower[strings.ToLower(name+"/"+se.Name())] = true
				}
			}
		}
	}

	seenMissing := make(map[string]bool)
	for _, m := range matches {
		ref := strings.TrimSpace(m[1])
		low := strings.ToLower(ref)
		// Ignore generic Fénix system files
		if low == "product.fdl" || low == "workflow.wdl" || low == "project_spec.md" || low == "answered.md" || low == "fenix.json" {
			continue
		}
		if !existingByLower[low] && !seenMissing[low] {
			seenMissing[low] = true
			missing = append(missing, ref)
		}
	}
	return missing, available
}

// ExecuteStep runs (or resumes with userAnswer) the specialist agent at plan.Steps[stepIdx].
func (o *DynamicOrchestrator) ExecuteStep(ctx context.Context, plan *OrchestratorPlan, stepIdx int, userAnswer string) (*AgentLoopResult, error) {
	if plan == nil || stepIdx < 0 || stepIdx >= len(plan.Steps) {
		return nil, fmt.Errorf("invalid step index %d", stepIdx)
	}
	step := &plan.Steps[stepIdx]
	plan.ActiveStepIdx = stepIdx
	step.Status = "Running"
	step.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if o.Provider != nil {
		step.LastProvider = o.Provider.ProviderName()
	}
	plan.Status = "Running"

	projAgentsDir := filepath.Join(plan.ProjectRoot, ".fenix", "agents")
	allAgents, _ := agents.LoadLayeredAgents(o.SystemAgentsDir, projAgentsDir)
	ag := matchEnabledAgent(filterEnabledAgents(allAgents), step.AgentID)
	if ag == nil {
		step.Status = "Failed"
		return nil, fmt.Errorf("agent %q is not available or is disabled", step.AgentID)
	}

	policy := o.Policy
	if policy.DeleteInProject == "" {
		policy = security.DefaultPermissionPolicy()
	}
	exec, err := tools.NewExecutor(plan.ProjectRoot, ag.ID, policy)
	if err != nil {
		step.Status = "Failed"
		return nil, err
	}
	exec.EnvProbe = o.EnvProbe
	exec.Board = o.Board

	var history []contracts.Message
	if step.LoopResult != nil && len(step.LoopResult.History) > 0 {
		history = append(history, step.LoopResult.History...)
		if strings.TrimSpace(userAnswer) != "" {
			history = append(history, contracts.Message{
				Role:    "user",
				Content: fmt.Sprintf("User answered your question: %s\nContinue your task using this decision.", userAnswer),
			})
		}
	} else if strings.TrimSpace(userAnswer) != "" {
		// Pre-step deterministic guard answer (e.g. missing referenced file clarification)
		step.Goal += fmt.Sprintf("\n\n[User clarification]: %s", strings.TrimSpace(userAnswer))
	}

	ctxMD := buildPlanContextMarkdown(plan, stepIdx)
	if decisions, err := LoadDecisions(plan.ProjectRoot); err == nil {
		if packet, err := WriteContinuityArtifacts(plan, stepIdx, decisions); err == nil && packet != "" {
			ctxMD = packet
		}
	}
	maxSteps := o.MaxStepsPerRun
	if maxSteps <= 0 {
		maxSteps = 100
	}

	var verifier AgentVerifier
	if step.StageName == "Testing" || step.StageName == "Backend" || step.StageName == "Frontend" || step.StageName == "Implementation" {
		verifier = func(vctx context.Context, _ *AgentLoopResult) []validators.ValidationEvidence {
			var evs []validators.ValidationEvidence
			if step.StageName == "Testing" {
				autoVal := &validators.AutoTestSuiteValidator{}
				evs = append(evs, autoVal.Run(vctx, validators.ValidationContext{
					WorkDir:         plan.ProjectRoot,
					StageName:       step.StageName,
					CompileRequired: true,
				}))
			}
			return evs
		}
	}

	var res *AgentLoopResult
	mode := strings.ToLower(strings.TrimSpace(o.ExecutionMode))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(plan.ExecutionMode))
	}
	if mode == "native-stage" && o.Provider != nil {
		if prof, ok := ResolveNativeCLIProfile(o.Provider.ProviderName(), step.AgentID); ok {
			plan.ExecutionMode = "native-stage"
			res = RunNativeStage(ctx, NativeStageConfig{
				Profile:           prof,
				Agent:             ag,
				ProjectRoot:       plan.ProjectRoot,
				StageName:         step.StageName,
				Goal:              step.Goal,
				ContinuityContext: ctxMD,
				ExecCommand:       o.NativeExec,
				OnOutputLine: func(line string) {
					if o.OnOutputLine != nil {
						o.OnOutputLine(step.StageName, line)
					}
				},
			})
		}
	}
	if res == nil {
		res = RunAgentLoop(ctx, AgentLoopConfig{
			Agent:            ag,
			Provider:         o.Provider,
			Executor:         exec,
			ProjectRoot:      plan.ProjectRoot,
			Goal:             step.Goal,
			ContextMarkdown:  ctxMD,
			MaxSteps:         maxSteps,
			MaxVerifyRetries: 2,
			Verifier:         verifier,
			History:          history,
			OnStep: func(rec tools.ToolExecutionRecord) {
				if o.OnToolStep != nil {
					o.OnToolStep(step.StageName, rec)
				}
			},
		})
	}

	step.LoopResult = res
	switch res.Status {
	case AgentStatusCompleted:
		if step.RequiresHumanGate {
			step.Status = "AwaitingGate"
			plan.Status = "AwaitingGate"
		} else {
			step.Status = "Completed"
		}
	case AgentStatusAwaitingUser:
		step.Status = "AwaitingUser"
		plan.Status = "AwaitingUser"
	case AgentStatusAwaitingApproval:
		step.Status = "AwaitingApproval"
		plan.Status = "AwaitingApproval"
	case AgentStatusHandedOff:
		now := time.Now().UTC().Format(time.RFC3339)
		targetIdx := resolveHandoffTargetIdx(plan.Steps, stepIdx, res.HandoffTarget)
		if targetIdx == stepIdx {
			plan.HandoffHistory = append(plan.HandoffHistory, HandoffRecord{
				FromStepIdx: stepIdx,
				FromAgentID: step.AgentID,
				ToStepIdx:   targetIdx,
				ToAgentID:   step.AgentID,
				Kind:        "blocked_self",
				Reason:      res.HandoffReason,
				Timestamp:   now,
			})
			q := fmt.Sprintf("Handoff bloqueado: %s (%s) intentó transferirse la tarea a sí mismo (%s). Motivo: %s",
				step.StageName, step.AgentID, res.HandoffTarget, res.HandoffReason)
			res.Status = AgentStatusAwaitingUser
			res.PendingQuestion = q
			res.PendingOptions = []string{"Reanudar este paso", "Avanzar al siguiente paso"}
			res.Summary = q
			step.Status = "AwaitingUser"
			plan.Status = "AwaitingUser"
			break
		}
		if targetIdx >= 0 {
			maxHandoffs := o.MaxHandoffs
			if maxHandoffs <= 0 {
				maxHandoffs = defaultMaxTotalHandoffs
			}
			sameEdgeCount := 0
			executedHandoffs := 0
			for _, h := range plan.HandoffHistory {
				if h.Kind == "blocked_self" || h.Kind == "blocked_cycle" {
					continue
				}
				executedHandoffs++
				if h.FromStepIdx == stepIdx && h.ToStepIdx == targetIdx {
					sameEdgeCount++
				}
			}
			if sameEdgeCount >= defaultMaxSameHandoff || executedHandoffs >= maxHandoffs {
				targetStep := plan.Steps[targetIdx]
				plan.HandoffHistory = append(plan.HandoffHistory, HandoffRecord{
					FromStepIdx: stepIdx,
					FromAgentID: step.AgentID,
					ToStepIdx:   targetIdx,
					ToAgentID:   targetStep.AgentID,
					Kind:        "blocked_cycle",
					Reason:      res.HandoffReason,
					Timestamp:   now,
				})
				q := fmt.Sprintf("Bucle de handoffs detenido (%d transferencias acumuladas): %s (%s) intentó volver a transferir a %s (%s). Motivo: %s",
					executedHandoffs, step.StageName, step.AgentID, targetStep.StageName, targetStep.AgentID, res.HandoffReason)
				res.Status = AgentStatusAwaitingUser
				res.PendingQuestion = q
				res.PendingOptions = []string{"Reanudar este paso", "Avanzar al siguiente paso"}
				res.Summary = q
				step.Status = "AwaitingUser"
				plan.Status = "AwaitingUser"
				break
			}
			step.Status = "HandedOff"
			kind := "handoff"
			if targetIdx < stepIdx {
				kind = "return"
			}
			plan.HandoffHistory = append(plan.HandoffHistory, HandoffRecord{
				FromStepIdx: stepIdx,
				FromAgentID: step.AgentID,
				ToStepIdx:   targetIdx,
				ToAgentID:   plan.Steps[targetIdx].AgentID,
				Kind:        kind,
				Reason:      res.HandoffReason,
				Timestamp:   now,
			})
			plan.Steps[targetIdx].Goal += fmt.Sprintf("\n\n[Handoff from %s]: %s", step.AgentID, res.HandoffReason)
			plan.Steps[targetIdx].Status = "Pending"
			plan.Steps[targetIdx].LoopResult = nil
			// If handing off forward (e.g. Architecture -> DevOps for repo setup), remember to return back here!
			if targetIdx > stepIdx {
				ret := stepIdx
				plan.Steps[targetIdx].ReturnToStepIdx = &ret
			}
			plan.ActiveStepIdx = targetIdx
			break
		}
		step.Status = "HandedOff"
	default:
		step.Status = "Failed"
		plan.Status = "Failed"
	}

	step.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if decisions, err := LoadDecisions(plan.ProjectRoot); err == nil {
		_, _ = WriteContinuityArtifacts(plan, plan.ActiveStepIdx, decisions)
	}
	return res, nil
}

func resolveHandoffTargetIdx(steps []OrchestratorPlanStep, currentIdx int, target string) int {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return -1
	}
	// 1. Exact StageName match takes priority over shared AgentID (e.g. Discovery vs Requirements).
	for i := range steps {
		if strings.EqualFold(steps[i].StageName, trimmed) {
			return i
		}
	}
	// 2. Prefer a non-completed, non-self step matching AgentID.
	for i := range steps {
		if i != currentIdx && steps[i].Status != "Completed" && strings.EqualFold(steps[i].AgentID, trimmed) {
			return i
		}
	}
	// 3. Fallback to any other step matching AgentID.
	for i := range steps {
		if i != currentIdx && strings.EqualFold(steps[i].AgentID, trimmed) {
			return i
		}
	}
	// 4. Finally detect explicit self-handoff so the caller can pause instead of ignoring it.
	for i := range steps {
		if strings.EqualFold(steps[i].AgentID, trimmed) {
			return i
		}
	}
	return -1
}

func buildPlanContextMarkdown(plan *OrchestratorPlan, currentIdx int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("- Project: **%s** (`%s`)\n", plan.ProjectName, plan.ProjectRoot))
	if plan.IsBrownfield {
		b.WriteString(fmt.Sprintf("- Mode: **Brownfield** (existing stacks: %s; branch: `%s`)\n", strings.Join(plan.DetectedStacks, ", "), plan.WorkingBranch))
	} else {
		b.WriteString("- Mode: **Greenfield** (new project)\n")
	}
	if len(plan.RequestedStacks) > 0 {
		b.WriteString(fmt.Sprintf("- Requested Stack: %s\n", strings.Join(plan.RequestedStacks, ", ")))
	}
	if plan.Preflight != nil {
		b.WriteString("\n" + plan.Preflight.FormatMarkdown() + "\n")
	}
	if len(plan.Steps) > 0 {
		b.WriteString("\n### Authoritative DynamicOrchestrator Plan State\n")
		b.WriteString("This plan (`_fenix/artifacts/orchestrator-plan.json`) is the live execution state. ")
		b.WriteString("Do NOT block or hand off asking for external `EngineeringIR`, `policy-manifest.json`, or SQLite approval rows when prior stages are already marked `Completed` and deliverables exist on disk; inspect the real project files and continue.\n")
		for i, st := range plan.Steps {
			marker := ""
			if i == currentIdx {
				marker = " ← current"
			}
			b.WriteString(fmt.Sprintf("- [%d] **%s** (`%s`): `%s`%s\n", i, st.StageName, st.AgentID, st.Status, marker))
		}
	}
	if currentIdx > 0 {
		b.WriteString("\n### Completed Previous Steps\n")
		for i := 0; i < currentIdx; i++ {
			prev := plan.Steps[i]
			if prev.LoopResult != nil && prev.LoopResult.Summary != "" {
				b.WriteString(fmt.Sprintf("- **%s (%s)**: %s\n", prev.StageName, prev.AgentID, prev.LoopResult.Summary))
			}
		}
	}
	return b.String()
}

func filterEnabledAgents(list []*agents.AgentSpec) []*agents.AgentSpec {
	var out []*agents.AgentSpec
	for _, a := range list {
		if a != nil && !a.Disabled {
			out = append(out, a)
		}
	}
	return out
}

func matchEnabledAgent(enabled []*agents.AgentSpec, preferred string) *agents.AgentSpec {
	if ag := agents.ResolveForProcessor(enabled, preferred); ag != nil {
		return ag
	}
	low := strings.ToLower(strings.TrimSpace(preferred))
	for _, a := range enabled {
		if strings.EqualFold(a.ID, low) || strings.EqualFold(a.Role, low) || strings.Contains(strings.ToLower(a.ID), low) {
			return a
		}
	}
	return nil
}

func needsDatabase(lowDesc string, defaultTrue bool) bool {
	if strings.Contains(lowDesc, "sin base de datos") || strings.Contains(lowDesc, "stateless") {
		return false
	}
	if strings.Contains(lowDesc, "postgres") || strings.Contains(lowDesc, "sql") || strings.Contains(lowDesc, "mongo") || strings.Contains(lowDesc, "base de datos") || strings.Contains(lowDesc, "database") {
		return true
	}
	return defaultTrue
}

func needsFrontendOrUI(lowDesc string, detectedStacks []string) bool {
	if strings.Contains(lowDesc, "solo api") || strings.Contains(lowDesc, "cli only") || strings.Contains(lowDesc, "headless") {
		return false
	}
	for _, s := range detectedStacks {
		ls := strings.ToLower(s)
		if strings.Contains(ls, "react") || strings.Contains(ls, "angular") || strings.Contains(ls, "next") || strings.Contains(ls, "vue") || strings.Contains(ls, "flutter") {
			return true
		}
	}
	return strings.Contains(lowDesc, "web") || strings.Contains(lowDesc, "frontend") || strings.Contains(lowDesc, "pantalla") || strings.Contains(lowDesc, "ui") || strings.Contains(lowDesc, "app")
}

// ParseDefinitionAuditVerdict extracts an independent PASS/FAIL verdict from solution-architect's output.
// Fail-closed: returns false unless an explicit PASS verdict is present without contradictory FAIL signals.
func ParseDefinitionAuditVerdict(summary string) bool {
	up := strings.ToUpper(strings.TrimSpace(summary))
	if up == "" {
		return false
	}
	if strings.Contains(up, "VERDICT: FAIL") || strings.Contains(up, "VEREDICTO: FAIL") ||
		strings.Contains(up, "REQUEST CHANGES") || strings.Contains(up, "NO APROBADO") ||
		strings.Contains(up, "NOT APPROVED") {
		return false
	}
	return strings.Contains(up, "VERDICT: PASS") || strings.Contains(up, "VEREDICTO: PASS") ||
		strings.Contains(up, "VERDICT: APPROVED") || strings.Contains(up, "DEFINICIÓN APROBADA")
}

func needsMobile(lowDesc string) bool {
	return strings.Contains(lowDesc, "mobile") || strings.Contains(lowDesc, "móvil") || strings.Contains(lowDesc, "movil") || strings.Contains(lowDesc, "flutter") || strings.Contains(lowDesc, "react native") || strings.Contains(lowDesc, "maui") || strings.Contains(lowDesc, "android") || strings.Contains(lowDesc, "ios")
}
