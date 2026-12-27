package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/brownfield"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/policies"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/validators"
)

// GateDecision represents the human (or automated) decision at a WDL Gate (SPEC-104).
type GateDecision struct {
	Approved   bool   `json:"approved"`
	ApprovedBy string `json:"approved_by,omitempty"`
	Comment    string `json:"comment,omitempty"`
}

// GateHandler evaluates a WDL HumanApproval gate.
type GateHandler func(ctx context.Context, stageName string, gate *grammar.GateNode) (GateDecision, error)

// AutoApproveGateHandler approves every gate immediately (useful for CI/dry-run).
func AutoApproveGateHandler(ctx context.Context, stageName string, gate *grammar.GateNode) (GateDecision, error) {
	approver := "auto-approve"
	if len(gate.Approvers) > 0 {
		approver = gate.Approvers[0] + " (auto)"
	}
	return GateDecision{Approved: true, ApprovedBy: approver}, nil
}

// SuspendOnGateHandler suspends the pipeline when a human approval gate is reached.
func SuspendOnGateHandler(ctx context.Context, stageName string, gate *grammar.GateNode) (GateDecision, error) {
	return GateDecision{Approved: false, Comment: "awaiting human approval"}, nil
}

// ProcessorExecutionRecord captures the outcome of a single processor execution inside a stage.
type ProcessorExecutionRecord struct {
	ProcessorName     string                          `json:"processor_name"`
	AgentID           string                          `json:"agent_id,omitempty"`
	AgentVersion      string                          `json:"agent_version,omitempty"`
	PolicyManifestSHA string                          `json:"policy_manifest_sha256,omitempty"`
	AppliedPolicies   []string                        `json:"applied_policies,omitempty"`
	PolicyTokensEst   int                             `json:"policy_tokens_est,omitempty"`
	SelfHealAttempts  int                             `json:"self_heal_attempts,omitempty"`
	Validations       []validators.ValidationEvidence `json:"validations,omitempty"`
	Status            string                          `json:"status"`
	Attempts          int                             `json:"attempts"`
	ArtifactID        string                          `json:"artifact_id,omitempty"`
	DeliverableFile   string                          `json:"deliverable_file,omitempty"`
	PackageID         string                          `json:"package_id,omitempty"`
	Duration          time.Duration                   `json:"duration"`
	Error             string                          `json:"error,omitempty"`
}

// StageExecutionRecord captures the outcome of executing a WDL stage.
type StageExecutionRecord struct {
	StageName      string                     `json:"stage_name"`
	Dependencies   []string                   `json:"dependencies,omitempty"`
	FanoutStrategy string                     `json:"fanout_strategy,omitempty"`
	Status         string                     `json:"status"` // Completed, Suspended, Failed
	Processors     []ProcessorExecutionRecord `json:"processors"`
	Gate           *GateDecision              `json:"gate,omitempty"`
	Duration       time.Duration              `json:"duration"`
}

// PendingGateInfo records details of a gate that suspended the pipeline.
type PendingGateInfo struct {
	StageName string   `json:"stage_name"`
	GateName  string   `json:"gate_name"`
	Timeout   string   `json:"timeout,omitempty"`
	Approvers []string `json:"approvers,omitempty"`
}

// WorkflowRunReport summarizes a full WDL pipeline execution and supports suspension/resume.
type WorkflowRunReport struct {
	WorkflowName   string                 `json:"workflow_name"`
	PipelineName   string                 `json:"pipeline_name"`
	WDLPath        string                 `json:"wdl_path,omitempty"`
	FDLPath        string                 `json:"fdl_path,omitempty"`
	GeneratedDir   string                 `json:"generated_dir,omitempty"`
	GeneratedFiles []string               `json:"generated_files,omitempty"`
	Status         string                 `json:"status"` // Completed, Suspended, Failed, Rejected
	SuspendedStage string                 `json:"suspended_stage,omitempty"`
	PendingGate    *PendingGateInfo       `json:"pending_gate,omitempty"`
	StartedAt      time.Time              `json:"started_at"`
	CompletedAt    time.Time              `json:"completed_at"`
	Duration       time.Duration          `json:"duration"`
	Stages         []StageExecutionRecord `json:"stages"`
	StageArtifacts map[string][]string    `json:"stage_artifacts,omitempty"`
	ArtifactPath   string                 `json:"artifact_path,omitempty"`
}

// StageEventSink receives real-time lifecycle events emitted during WDL pipeline execution
// (used by the EventBus and Web Dashboard SSE stream per ADR-0019).
type StageEventSink func(eventType string, payload map[string]any)

// WDLEngine orchestrates WDL Workflows, Pipelines (DAG), and Stages (Fan-Out / Gates) per SPEC-103.
type WDLEngine struct {
	kernel         *kernel.FenixKernel
	registry       *ProcessorRegistry
	gateHandler    GateHandler
	provider       contracts.AIProvider
	fdlPath        string
	outDir         string
	genMu          sync.Mutex
	generatedDir   string
	generatedFiles []string
	eventSink      StageEventSink
	agents          []*agents.AgentSpec
	policies        []*policies.PolicySpec
	policyResolver  *policies.PolicyResolver
	validators      []validators.ValidatorRunner
	maxHealAttempts int
	repoContext     *brownfield.RepoContext
}

// NewWDLEngine creates a new WDL Pipeline Engine.
func NewWDLEngine(k *kernel.FenixKernel, registry *ProcessorRegistry, gateHandler GateHandler) *WDLEngine {
	if gateHandler == nil {
		gateHandler = AutoApproveGateHandler
	}
	return &WDLEngine{
		kernel:          k,
		registry:        registry,
		gateHandler:     gateHandler,
		validators:      validators.DefaultStageValidators(),
		maxHealAttempts: 2,
	}
}

// WithOutputDir configures the directory where per-stage artifacts are persisted.
func (e *WDLEngine) WithOutputDir(dir string) *WDLEngine {
	e.outDir = dir
	return e
}

// WithEventSink attaches a callback to observe live stage/processor/gate lifecycle events.
func (e *WDLEngine) WithEventSink(sink StageEventSink) *WDLEngine {
	e.eventSink = sink
	return e
}

// WithAgents attaches layered system + project AgentSpecs so each processor receives
// its matching specialist prompt automatically.
func (e *WDLEngine) WithAgents(list []*agents.AgentSpec) *WDLEngine {
	e.agents = list
	return e
}

// WithPolicies attaches shared system + project policies so each processor receives
// only the policies applicable to its agent role.
func (e *WDLEngine) WithPolicies(list []*policies.PolicySpec) *WDLEngine {
	e.policies = list
	return e
}

// WithPolicyResolver attaches a SHA-256 verified PolicyResolver backed by policy-manifest.json.
func (e *WDLEngine) WithPolicyResolver(resolver *policies.PolicyResolver) *WDLEngine {
	e.policyResolver = resolver
	return e
}

// WithValidators overrides the executable validators run after each processor completes.
func (e *WDLEngine) WithValidators(runners ...validators.ValidatorRunner) *WDLEngine {
	e.validators = runners
	return e
}

// WithCodeGenContext enables real source code emission during Implementation stages
// and real test execution during Testing stages.
func (e *WDLEngine) WithCodeGenContext(fdlPath string, provider contracts.AIProvider) *WDLEngine {
	e.fdlPath = fdlPath
	e.provider = provider
	return e
}

// WithMaxHealAttempts configures the maximum number of bounded self-healing repair
// rounds when real tests fail in a Testing stage (default: 2; 0 disables self-healing).
func (e *WDLEngine) WithMaxHealAttempts(maxAttempts int) *WDLEngine {
	if maxAttempts < 0 {
		maxAttempts = 0
	}
	e.maxHealAttempts = maxAttempts
	return e
}

// WithRepoContext attaches a scanned brownfield repository context so agents inspect
// existing code and apply scoped changes on an isolated Git branch.
func (e *WDLEngine) WithRepoContext(rc *brownfield.RepoContext) *WDLEngine {
	e.repoContext = rc
	return e
}

func (e *WDLEngine) emitEvent(eventType string, payload map[string]any) {
	if e.eventSink != nil {
		e.eventSink(eventType, payload)
	}
}

// SelectPipeline picks the pipeline matching pipelineName, eventName, or the first pipeline.
func SelectPipeline(doc *grammar.WorkflowDocumentNode, pipelineName, eventName string) (*grammar.PipelineNode, error) {
	if len(doc.Pipelines) == 0 {
		return nil, fmt.Errorf("workflow %q has no pipelines", doc.WorkflowName)
	}

	if pipelineName == "" && eventName != "" {
		for _, trig := range doc.Triggers {
			if trig.EventName == eventName {
				pipelineName = trig.PipelineName
				break
			}
		}
		if pipelineName == "" {
			return nil, fmt.Errorf("no trigger found for event %q in workflow %q", eventName, doc.WorkflowName)
		}
	}

	if pipelineName == "" {
		return doc.Pipelines[0], nil
	}

	for _, p := range doc.Pipelines {
		if p.Name == pipelineName {
			return p, nil
		}
	}
	return nil, fmt.Errorf("pipeline %q not found in workflow %q", pipelineName, doc.WorkflowName)
}

// ExecutePipeline runs a WDL pipeline DAG respecting depends, fan-out strategies, retries, and gates.
func (e *WDLEngine) ExecutePipeline(ctx context.Context, workflowName string, pipeline *grammar.PipelineNode, input ProcessorInput) (*WorkflowRunReport, error) {
	return e.executePipelineWithState(ctx, workflowName, pipeline, input, nil)
}

func (e *WDLEngine) executePipelineWithState(
	ctx context.Context,
	workflowName string,
	pipeline *grammar.PipelineNode,
	input ProcessorInput,
	prior *WorkflowRunReport,
) (*WorkflowRunReport, error) {
	start := time.Now()
	report := &WorkflowRunReport{
		WorkflowName:   workflowName,
		PipelineName:   pipeline.Name,
		Status:         "Running",
		StartedAt:      start.UTC(),
		StageArtifacts: make(map[string][]string),
	}

	completedStages := make(map[string]bool)
	if prior != nil {
		report.WDLPath = prior.WDLPath
		report.FDLPath = prior.FDLPath
		report.GeneratedDir = prior.GeneratedDir
		report.GeneratedFiles = append([]string(nil), prior.GeneratedFiles...)
		if prior.GeneratedDir != "" {
			e.generatedDir = prior.GeneratedDir
			e.generatedFiles = append([]string(nil), prior.GeneratedFiles...)
		}
		report.StartedAt = prior.StartedAt
		for _, st := range prior.Stages {
			if st.Status == "Completed" {
				completedStages[st.StageName] = true
				report.Stages = append(report.Stages, st)
			}
		}
		for k, v := range prior.StageArtifacts {
			report.StageArtifacts[k] = append([]string(nil), v...)
		}
	}

	order, err := topologicalOrder(pipeline.Stages)
	if err != nil {
		report.Status = "Failed"
		report.CompletedAt = time.Now().UTC()
		report.Duration = time.Since(start)
		return report, err
	}

	for _, stage := range order {
		if completedStages[stage.Name] {
			continue
		}

		// Chain upstream artifact IDs from dependency stages into this stage's ProcessorInput.
		stageInput := input
		var upstreamIDs []string
		for _, dep := range stage.Dependencies {
			upstreamIDs = append(upstreamIDs, report.StageArtifacts[dep]...)
		}
		stageInput.UpstreamArtifactIDs = upstreamIDs

		e.emitEvent("stage.started", map[string]any{
			"workflow": workflowName,
			"pipeline": pipeline.Name,
			"stage":    stage.Name,
			"depends":  stage.Dependencies,
		})

		stageRec, stageErr := e.executeStage(ctx, stage, stageInput)
		report.Stages = append(report.Stages, stageRec)

		var producedIDs []string
		for _, pRec := range stageRec.Processors {
			if pRec.ArtifactID != "" {
				producedIDs = append(producedIDs, pRec.ArtifactID)
			}
		}
		if len(producedIDs) > 0 {
			report.StageArtifacts[stage.Name] = producedIDs
		}

		if stageErr != nil {
			e.emitEvent("stage.failed", map[string]any{
				"stage": stage.Name,
				"error": stageErr.Error(),
			})
			report.GeneratedDir = e.generatedDir
			report.GeneratedFiles = append([]string(nil), e.generatedFiles...)
			report.Status = "Failed"
			report.CompletedAt = time.Now().UTC()
			report.Duration = time.Since(start)
			return report, stageErr
		}

		if stageRec.Status == "Suspended" {
			report.GeneratedDir = e.generatedDir
			report.GeneratedFiles = append([]string(nil), e.generatedFiles...)
			report.Status = "Suspended"
			report.SuspendedStage = stage.Name
			if stage.Gate != nil {
				report.PendingGate = &PendingGateInfo{
					StageName: stage.Name,
					GateName:  stage.Gate.Name,
					Timeout:   stage.Gate.Timeout,
					Approvers: append([]string(nil), stage.Gate.Approvers...),
				}
			}
			e.emitEvent("gate.suspended", map[string]any{
				"stage":     stage.Name,
				"gate":      report.PendingGate,
				"approvers": stage.Gate.Approvers,
			})
			report.CompletedAt = time.Now().UTC()
			report.Duration = time.Since(start)
			return report, nil
		}

		e.emitEvent("stage.completed", map[string]any{
			"stage":      stage.Name,
			"duration":   stageRec.Duration.String(),
			"processors": len(stageRec.Processors),
		})
	}

	report.GeneratedDir = e.generatedDir
	report.GeneratedFiles = append([]string(nil), e.generatedFiles...)
	report.Status = "Completed"
	report.SuspendedStage = ""
	report.PendingGate = nil
	report.CompletedAt = time.Now().UTC()
	report.Duration = time.Since(start)
	e.emitEvent("workflow.completed", map[string]any{
		"workflow": workflowName,
		"pipeline": pipeline.Name,
		"duration": report.Duration.String(),
	})
	return report, nil
}

func (e *WDLEngine) executeStage(ctx context.Context, stage *grammar.StageNode, input ProcessorInput) (StageExecutionRecord, error) {
	stageStart := time.Now()
	rec := StageExecutionRecord{
		StageName:    stage.Name,
		Dependencies: append([]string(nil), stage.Dependencies...),
		Status:       "Running",
	}

	if stage.Fanout != nil {
		rec.FanoutStrategy = stage.Fanout.Strategy
		procRecs, err := e.executeFanout(ctx, stage.Fanout, input)
		rec.Processors = procRecs
		if err != nil {
			rec.Status = "Failed"
			rec.Duration = time.Since(stageStart)
			return rec, fmt.Errorf("stage %q fanout failed: %w", stage.Name, err)
		}
	} else if stage.Processor != nil {
		procRec, err := e.executeSingleProcessor(ctx, stage.Processor, input)
		rec.Processors = []ProcessorExecutionRecord{procRec}
		if err != nil {
			rec.Status = "Failed"
			rec.Duration = time.Since(stageStart)
			return rec, fmt.Errorf("stage %q processor %q failed: %w", stage.Name, stage.Processor.Name, err)
		}
	}

	if stage.Gate != nil {
		decision, err := e.gateHandler(ctx, stage.Name, stage.Gate)
		if err != nil {
			rec.Status = "Failed"
			rec.Duration = time.Since(stageStart)
			return rec, fmt.Errorf("stage %q gate %q error: %w", stage.Name, stage.Gate.Name, err)
		}
		rec.Gate = &decision
		if !decision.Approved {
			rec.Status = "Suspended"
			rec.Duration = time.Since(stageStart)
			return rec, nil
		}
	}

	rec.Status = "Completed"
	rec.Duration = time.Since(stageStart)
	return rec, nil
}

func (e *WDLEngine) executeSingleProcessor(ctx context.Context, procNode *grammar.ProcessorNode, input ProcessorInput) (ProcessorExecutionRecord, error) {
	proc, err := e.registry.Resolve(procNode.Name)
	if err != nil {
		return ProcessorExecutionRecord{
			ProcessorName: procNode.Name,
			Status:        "Failed",
			Error:         err.Error(),
		}, err
	}

	maxAttempts := 1
	if procNode.Policy != nil && procNode.Policy.Retry != nil {
		if n, parseErr := strconv.Atoi(procNode.Policy.Retry.Attempts); parseErr == nil && n > 0 {
			maxAttempts = n
		}
	}

	start := time.Now()
	var agentRole, agentVersion, manifestSHA string
	var policyTokens int
	var compileRequired bool
	var appliedPolicyIDs []string

	if agentSpec := agents.ResolveForProcessor(e.agents, procNode.Name); agentSpec != nil {
		input.AgentID = agentSpec.ID
		input.AgentPrompt = agentSpec.SystemPrompt()
		agentRole = agentSpec.Role
		agentVersion = agentSpec.Version
		compileRequired = strings.EqualFold(agentSpec.Quality.Compile, "required")
	}

	// Governed policy resolution: prefer SHA-256 verified PolicyResolver when the agent has a binding.
	// Any missing/tampered required policy blocks governed execution before invoking the LLM.
	if input.AgentID != "" && e.policyResolver != nil && e.policyResolver.HasBinding(input.AgentID) {
		res, resErr := e.policyResolver.ResolveForAgent(input.AgentID)
		if resErr != nil {
			rec := ProcessorExecutionRecord{
				ProcessorName: procNode.Name,
				AgentID:       input.AgentID,
				AgentVersion:  agentVersion,
				Status:        "Failed",
				Error:         fmt.Sprintf("policy resolution blocked execution: %v", resErr),
				Duration:      time.Since(start),
			}
			e.emitEvent("processor.failed", map[string]any{
				"processor": procNode.Name,
				"agent":     input.AgentID,
				"error":     rec.Error,
			})
			return rec, resErr
		}
		manifestSHA = res.ManifestSHA256
		policyTokens = res.EstimatedTokens
		for _, p := range res.Policies {
			appliedPolicyIDs = append(appliedPolicyIDs, fmt.Sprintf("%s@%s", p.ID, p.Version))
		}
		if res.PromptSection != "" {
			if input.AgentPrompt != "" {
				input.AgentPrompt += "\n\n" + res.PromptSection
			} else {
				input.AgentPrompt = res.PromptSection
			}
		}
		// Also layer any user/project-level policies (.fenix/policies/*.md) applicable to this role.
		if len(e.policies) > 0 {
			var projectOnly []*policies.PolicySpec
			for _, pol := range e.policies {
				if pol.SourceLayer == "project" && pol.AppliesToRole(agentRole) {
					projectOnly = append(projectOnly, pol)
				}
			}
			if projSection := policies.ComposePromptSection(projectOnly); projSection != "" {
				input.AgentPrompt += "\n\n" + projSection
				policyTokens += len(projSection) / 4
				for _, pol := range projectOnly {
					appliedPolicyIDs = append(appliedPolicyIDs, pol.ID+"@project")
				}
			}
		}
	} else if len(e.policies) > 0 {
		// Backward-compatible fallback for unbound/custom project agents.
		applicable := policies.FilterForRole(e.policies, agentRole)
		if policySection := policies.ComposePromptSection(applicable); policySection != "" {
			if input.AgentPrompt != "" {
				input.AgentPrompt += "\n\n" + policySection
			} else {
				input.AgentPrompt = policySection
			}
			policyTokens = len(policySection) / 4
			for _, pol := range applicable {
				appliedPolicyIDs = append(appliedPolicyIDs, pol.ID)
			}
		}
	}
	if e.repoContext != nil && e.repoContext.IsBrownfield {
		if summary := e.repoContext.PromptSummary(); summary != "" {
			if input.AgentPrompt != "" {
				input.AgentPrompt += "\n\n" + summary
			} else {
				input.AgentPrompt = summary
			}
		}
	}

	e.emitEvent("processor.started", map[string]any{
		"processor": procNode.Name,
		"agent":     input.AgentID,
		"policies":  len(appliedPolicyIDs),
	})
	var lastErr error
	var lastOut *ProcessorOutput
	attempts := 0

	for attempts = 1; attempts <= maxAttempts; attempts++ {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		out, procErr := proc.Process(ctx, input)
		if procErr == nil {
			lastOut = out
			lastErr = nil
			break
		}
		lastErr = procErr
	}

	rec := ProcessorExecutionRecord{
		ProcessorName:     procNode.Name,
		AgentID:           input.AgentID,
		AgentVersion:      agentVersion,
		PolicyManifestSHA: manifestSHA,
		AppliedPolicies:   appliedPolicyIDs,
		PolicyTokensEst:   policyTokens,
		Attempts:          attempts,
		Duration:          time.Since(start),
	}

	if lastErr != nil {
		rec.Status = "Failed"
		rec.Error = lastErr.Error()
		e.emitEvent("processor.failed", map[string]any{
			"processor": procNode.Name,
			"error":     lastErr.Error(),
		})
		return rec, lastErr
	}

	rec.Status = "Completed"
	var deliverableFullPath string
	if lastOut != nil {
		if lastOut.Artifact != nil {
			rec.ArtifactID = lastOut.Artifact.ID
			if e.outDir != "" {
				filename := fmt.Sprintf("stage-%s.json", strings.ToLower(procNode.Name))
				_, _ = ir.WriteArtifact(e.outDir, filename, lastOut.Artifact)
			}
		}
		if strings.TrimSpace(lastOut.Markdown) != "" && e.outDir != "" {
			_ = os.MkdirAll(e.outDir, 0o755)
			mdContent := lastOut.Markdown

			// Real source code emission during Implementation stages when FDL is available.
			if isCodeEmissionProcessor(procNode.Name) && e.fdlPath != "" {
				targetDir := ""
				useBrownfield := false
				repoSummary := ""
				branchSlug := "implementation"
				if e.repoContext != nil && e.repoContext.IsBrownfield {
					targetDir = e.repoContext.RootDir
					useBrownfield = true
					repoSummary = e.repoContext.PromptSummary()
					if input.IR != nil && strings.TrimSpace(input.IR.Product.Name) != "" {
						branchSlug = input.IR.Product.Name
					}
				} else if e.outDir != "" {
					prodSlug := "app"
					if input.IR != nil && strings.TrimSpace(input.IR.Product.Name) != "" {
						prodSlug = strings.ToLower(strings.TrimSpace(input.IR.Product.Name))
					}
					targetDir = filepath.Join(e.outDir, "generated", prodSlug)
				}
				genRes, genErr := RunGenerate(ctx, CodeGenOptions{
					FDLPath:            e.fdlPath,
					OutDir:             e.outDir,
					TargetDir:          targetDir,
					Provider:           e.provider,
					Apply:              true,
					RepoContext:        repoSummary,
					UseBrownfieldPatch: useBrownfield,
					BrownfieldBranch:   branchSlug,
				})
				if genErr != nil {
					rec.Status = "Failed"
					rec.Error = fmt.Sprintf("real code generation failed: %v", genErr)
					e.emitEvent("processor.failed", map[string]any{
						"processor": procNode.Name,
						"error":     rec.Error,
					})
					return rec, genErr
				}
				e.genMu.Lock()
				e.generatedDir = genRes.TargetDir
				e.generatedFiles = nil
				var fb strings.Builder
				fb.WriteString("\n\n## Código Fuente Generado en Disco\n\n")
				fmt.Fprintf(&fb, "- **Carpeta destino:** `%s`\n", genRes.TargetDir)
				if genRes.BranchName != "" {
					fmt.Fprintf(&fb, "- **Rama Git aislada (Brownfield):** `%s`\n", genRes.BranchName)
				}
				for _, ch := range genRes.Changes {
					e.generatedFiles = append(e.generatedFiles, ch.Path)
					fmt.Fprintf(&fb, "- `%s` (%s)\n", ch.Path, ch.Action)
				}
				if genRes.DiffStat != "" {
					fmt.Fprintf(&fb, "\n### Git Status\n```\n%s\n```\n", genRes.DiffStat)
				}
				e.genMu.Unlock()
				mdContent += fb.String()
			}

			mdFilename := fmt.Sprintf("stage-%s.md", strings.ToLower(procNode.Name))
			deliverableFullPath = filepath.Join(e.outDir, mdFilename)
			if wErr := os.WriteFile(deliverableFullPath, []byte(mdContent), 0o644); wErr == nil {
				rec.DeliverableFile = mdFilename
			}
		}
		if lastOut.Handle != nil {
			rec.PackageID = lastOut.Handle.PackageID
		}
	}

	// Execute real, tool-backed validators and enforce quality gate readiness (never trust LLM prose).
	e.genMu.Lock()
	genDir := e.generatedDir
	e.genMu.Unlock()

	runners := append([]validators.ValidatorRunner(nil), e.validators...)
	if isTestExecutionProcessor(procNode.Name) && genDir != "" {
		runners = append(runners, &validators.AutoTestSuiteValidator{})
	}
	if len(runners) > 0 {
		vctx := validators.ValidationContext{
			StageName:         procNode.Name,
			AgentID:           input.AgentID,
			DeliverablePath:   deliverableFullPath,
			WorkDir:           genDir,
			CompileRequired:   compileRequired || isTestExecutionProcessor(procNode.Name),
			PolicyManifestSHA: manifestSHA,
			ResolvedPolicies:  len(appliedPolicyIDs),
		}
		runAllValidators := func() []validators.ValidationEvidence {
			evs := make([]validators.ValidationEvidence, 0, len(runners))
			for _, runner := range runners {
				evs = append(evs, runner.Run(ctx, vctx))
			}
			return evs
		}

		evidences := runAllValidators()

		// Bounded Self-Healing Loop: when real automated tests fail on generated code,
		// feed the exact compiler/test failure back to code generation and re-run tests.
		if isTestExecutionProcessor(procNode.Name) && genDir != "" && e.fdlPath != "" && e.maxHealAttempts > 0 {
			for attempt := 1; attempt <= e.maxHealAttempts; attempt++ {
				failReason, failed := findAutoTestFailure(evidences)
				if !failed {
					break
				}
				rec.SelfHealAttempts = attempt
				e.emitEvent("self_heal.started", map[string]any{
					"processor": procNode.Name,
					"attempt":   attempt,
					"max":       e.maxHealAttempts,
					"error":     failReason,
				})

				backendAgent := agents.ResolveForProcessor(e.agents, "BackendProcessor")
				_, repairErr := RunGenerate(ctx, CodeGenOptions{
					FDLPath:       e.fdlPath,
					OutDir:        e.outDir,
					TargetDir:     genDir,
					Provider:      e.provider,
					Agent:         backendAgent,
					Apply:         true,
					RepairError:   failReason,
					RepairAttempt: attempt,
				})
				if repairErr != nil {
					e.emitEvent("self_heal.failed", map[string]any{
						"processor": procNode.Name,
						"attempt":   attempt,
						"error":     repairErr.Error(),
					})
					break
				}

				evidences = runAllValidators()
				if _, stillFailed := findAutoTestFailure(evidences); !stillFailed {
					e.emitEvent("self_heal.succeeded", map[string]any{
						"processor": procNode.Name,
						"attempt":   attempt,
					})
					break
				}
				e.emitEvent("self_heal.failed", map[string]any{
					"processor": procNode.Name,
					"attempt":   attempt,
					"error":     "tests still failing after repair attempt",
				})
			}
		}

		rec.Validations = evidences
		if gateErr := validators.EvaluateGateReadiness(evidences); gateErr != nil {
			rec.Status = "Failed"
			rec.Error = gateErr.Error()
			e.emitEvent("processor.failed", map[string]any{
				"processor": procNode.Name,
				"error":     gateErr.Error(),
			})
			return rec, gateErr
		}
	}

	e.emitEvent("processor.completed", map[string]any{
		"processor":   procNode.Name,
		"artifact_id": rec.ArtifactID,
		"deliverable": rec.DeliverableFile,
		"duration":    rec.Duration.String(),
	})
	return rec, nil
}

func (e *WDLEngine) executeFanout(ctx context.Context, fanout *grammar.FanoutNode, input ProcessorInput) ([]ProcessorExecutionRecord, error) {
	total := len(fanout.Processors)
	if total == 0 {
		return nil, fmt.Errorf("fanout has no processors")
	}

	strategy := fanout.Strategy
	if strategy == "" {
		strategy = "wait-all"
	}

	requiredSuccesses := total
	switch strategy {
	case "wait-all":
		requiredSuccesses = total
	case "wait-first":
		requiredSuccesses = 1
	case "quorum":
		minN, err := strconv.Atoi(fanout.Minimum)
		if err != nil || minN < 1 {
			return nil, fmt.Errorf("invalid quorum minimum %q", fanout.Minimum)
		}
		requiredSuccesses = minN
	default:
		return nil, fmt.Errorf("unsupported fanout strategy %q", strategy)
	}

	fanoutCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type indexedResult struct {
		idx int
		rec ProcessorExecutionRecord
		err error
	}

	resultsCh := make(chan indexedResult, total)
	var wg sync.WaitGroup

	for i, pNode := range fanout.Processors {
		wg.Add(1)
		go func(idx int, pn *grammar.ProcessorNode) {
			defer wg.Done()
			rec, err := e.executeSingleProcessor(fanoutCtx, pn, input)
			resultsCh <- indexedResult{idx: idx, rec: rec, err: err}
		}(i, pNode)
	}

	go func() {
		wg.Wait()
		close(resultsCh)
	}()

	records := make([]ProcessorExecutionRecord, total)
	successes := 0
	failures := 0
	var firstErr error
	satisfied := false

	for res := range resultsCh {
		records[res.idx] = res.rec
		if res.err == nil {
			successes++
			if !satisfied && successes >= requiredSuccesses && strategy != "wait-all" {
				satisfied = true
				cancel()
			}
		} else {
			failures++
			if firstErr == nil {
				firstErr = res.err
			}
			// Fail fast if wait-all fails or quorum becomes impossible.
			if strategy == "wait-all" || (total-failures) < requiredSuccesses {
				cancel()
			}
		}
	}

	if successes < requiredSuccesses {
		if firstErr != nil {
			return records, fmt.Errorf("strategy %s required %d successes, got %d: %w", strategy, requiredSuccesses, successes, firstErr)
		}
		return records, fmt.Errorf("strategy %s required %d successes, got %d", strategy, requiredSuccesses, successes)
	}

	return records, nil
}

// topologicalOrder sorts stages using Kahn's algorithm while preserving declaration order as tie-breaker.
func topologicalOrder(stages []*grammar.StageNode) ([]*grammar.StageNode, error) {
	byName := make(map[string]*grammar.StageNode, len(stages))
	inDegree := make(map[string]int, len(stages))
	dependents := make(map[string][]string, len(stages))

	for _, s := range stages {
		byName[s.Name] = s
		inDegree[s.Name] = 0
	}

	for _, s := range stages {
		for _, dep := range s.Dependencies {
			if _, ok := byName[dep]; !ok {
				return nil, fmt.Errorf("stage %q depends on unknown stage %q", s.Name, dep)
			}
			inDegree[s.Name]++
			dependents[dep] = append(dependents[dep], s.Name)
		}
	}

	var ready []string
	for _, s := range stages {
		if inDegree[s.Name] == 0 {
			ready = append(ready, s.Name)
		}
	}

	var ordered []*grammar.StageNode
	for len(ready) > 0 {
		curr := ready[0]
		ready = ready[1:]
		ordered = append(ordered, byName[curr])

		for _, next := range dependents[curr] {
			inDegree[next]--
			if inDegree[next] == 0 {
				ready = append(ready, next)
			}
		}
	}

	if len(ordered) != len(stages) {
		return nil, fmt.Errorf("cycle detected in pipeline stage dependencies")
	}
	return ordered, nil
}

// WDLRunOptions configures a WDL workflow execution.
type WDLRunOptions struct {
	WDLPath      string
	FDLPath      string // Optional: builds EngineeringIR as input context
	PipelineName string // Optional: specific pipeline to execute
	EventName    string // Optional: select pipeline by WDL trigger event
	OutDir       string
	Provider     contracts.AIProvider
	GateHandler  GateHandler
	EventSink    StageEventSink
}

// RunWDL parses, validates, and executes a WDL workflow file end-to-end.
func RunWDL(ctx context.Context, opts WDLRunOptions) (*WorkflowRunReport, error) {
	valRes, err := parser.ValidateFile(opts.WDLPath)
	if err != nil {
		return nil, err
	}
	if valRes.Language != parser.LangWDL {
		return nil, fmt.Errorf("expected a .wdl file, got %s", valRes.Language)
	}
	if valRes.HasErrors() {
		return nil, fmt.Errorf("WDL validation failed for %s: %s", opts.WDLPath, valRes.Diagnostics[0].String())
	}

	wdlDoc, ok := valRes.Node.(*grammar.WorkflowDocumentNode)
	if !ok {
		return nil, fmt.Errorf("unexpected WDL AST root type %T", valRes.Node)
	}

	pipeline, err := SelectPipeline(wdlDoc, opts.PipelineName, opts.EventName)
	if err != nil {
		return nil, err
	}

	outDir := opts.OutDir
	if outDir == "" {
		outDir = filepath.Join("_fenix", "artifacts")
	}

	var procInput ProcessorInput
	if opts.FDLPath != "" {
		buildRes, buildErr := RunBuild(opts.FDLPath, outDir)
		if buildErr != nil {
			return nil, buildErr
		}
		procInput = ProcessorInput{
			SourceArtifact: buildRes.Artifact,
			IR:             buildRes.EngineeringIR,
		}
	} else {
		// Provide a minimal workflow-scoped EngineeringIR when no FDL file is specified.
		defaultIR := &ir.EngineeringIR{
			SchemaVersion: "1.0",
			Product: ir.ProductIR{
				ID:   "prod:workflow_" + wdlDoc.WorkflowName,
				Name: wdlDoc.WorkflowName,
			},
			Features:     []ir.FeatureIR{},
			Dependencies: []ir.DependencyEdge{},
		}
		defaultArt, artErr := ir.NewArtifact("EngineeringIR", "v1.0.0", "Engine: fenix.wdl_pipeline_engine@1.0", ir.ArtifactRelations{}, defaultIR)
		if artErr != nil {
			return nil, artErr
		}
		procInput = ProcessorInput{
			SourceArtifact: defaultArt,
			IR:             defaultIR,
		}
	}

	k := kernel.NewKernel()
	if err := k.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize kernel: %w", err)
	}
	defer k.Shutdown(ctx)

	reg := NewProcessorRegistry(k, opts.Provider)
	agentList, _ := agents.LoadLayeredAgents(filepath.Join("fenix-system", "agents"), filepath.Join(filepath.Dir(opts.WDLPath), ".fenix", "agents"))
	policyList, _ := policies.LoadLayeredPolicies(filepath.Join("fenix-system", "policies"), filepath.Join(filepath.Dir(opts.WDLPath), ".fenix", "policies"))
	policyResolver, _, _ := policies.NewPolicyResolver("fenix-system")
	var repoCtx *brownfield.RepoContext
	if opts.FDLPath != "" {
		if rc, rErr := brownfield.ScanRepository(filepath.Dir(opts.FDLPath)); rErr == nil && rc.IsBrownfield {
			repoCtx = rc
		}
	}
	engine := NewWDLEngine(k, reg, opts.GateHandler).
		WithOutputDir(outDir).
		WithEventSink(opts.EventSink).
		WithAgents(agentList).
		WithPolicies(policyList).
		WithPolicyResolver(policyResolver).
		WithCodeGenContext(opts.FDLPath, opts.Provider).
		WithRepoContext(repoCtx)

	report, runErr := engine.ExecutePipeline(ctx, wdlDoc.WorkflowName, pipeline, procInput)
	if report != nil {
		report.WDLPath = opts.WDLPath
		report.FDLPath = opts.FDLPath
		persistWorkflowReport(outDir, procInput.SourceArtifact, report)
	}

	return report, runErr
}

// ResumeOptions configures resuming a suspended WDL workflow after a human gate decision.
// Decision may be "approve" (default), "reject", or "request_changes".
type ResumeOptions struct {
	ReportPath      string
	Decision        string
	ApprovedBy      string
	Comment         string
	Provider        contracts.AIProvider
	AutoApproveNext bool
	EventSink       StageEventSink
}

// ResumeWDL loads a suspended workflow-run.json artifact, approves its pending gate,
// skips already-completed stages, and executes the remaining stages of the DAG.
func ResumeWDL(ctx context.Context, opts ResumeOptions) (*WorkflowRunReport, error) {
	if opts.ReportPath == "" {
		opts.ReportPath = filepath.Join("_fenix", "artifacts", "workflow-run.json")
	}

	art, err := ir.ReadArtifact(opts.ReportPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read workflow report %s: %w", opts.ReportPath, err)
	}

	payloadBytes, err := json.Marshal(art.Payload)
	if err != nil {
		return nil, err
	}
	var prior WorkflowRunReport
	if err := json.Unmarshal(payloadBytes, &prior); err != nil {
		return nil, fmt.Errorf("invalid workflow report payload: %w", err)
	}

	if prior.Status != "Suspended" {
		return &prior, fmt.Errorf("workflow %q is in status %q, not Suspended", prior.WorkflowName, prior.Status)
	}
	if prior.WDLPath == "" {
		return nil, fmt.Errorf("workflow report does not record WDLPath")
	}

	approver := opts.ApprovedBy
	if approver == "" {
		if prior.PendingGate != nil && len(prior.PendingGate.Approvers) > 0 {
			approver = prior.PendingGate.Approvers[0]
		} else {
			approver = "human-approver"
		}
	}

	decision := strings.ToLower(strings.TrimSpace(opts.Decision))
	if decision == "" {
		decision = "approve"
	}

	outDir := filepath.Dir(opts.ReportPath)

	// Handle explicit human rejection: record decision, stop pipeline cleanly.
	if decision == "reject" {
		for i := range prior.Stages {
			if prior.Stages[i].StageName == prior.SuspendedStage && prior.Stages[i].Status == "Suspended" {
				prior.Stages[i].Status = "Rejected"
				prior.Stages[i].Gate = &GateDecision{
					Approved:   false,
					ApprovedBy: approver,
					Comment:    opts.Comment,
				}
				break
			}
		}
		prior.Status = "Rejected"
		prior.PendingGate = nil
		prior.CompletedAt = time.Now().UTC()
		persistWorkflowReport(outDir, nil, &prior)
		if opts.EventSink != nil {
			opts.EventSink("gate.rejected", map[string]any{
				"stage":       prior.SuspendedStage,
				"approved_by": approver,
				"comment":     opts.Comment,
			})
		}
		return &prior, nil
	}

	// For "approve", mark the suspended stage as Completed so execution continues with downstream stages.
	// For "request_changes", leave the suspended stage uncompleted so it re-executes with HumanFeedback.
	if decision == "approve" {
		for i := range prior.Stages {
			if prior.Stages[i].StageName == prior.SuspendedStage && prior.Stages[i].Status == "Suspended" {
				prior.Stages[i].Status = "Completed"
				prior.Stages[i].Gate = &GateDecision{
					Approved:   true,
					ApprovedBy: approver,
					Comment:    opts.Comment,
				}
				break
			}
		}
	}

	valRes, err := parser.ValidateFile(prior.WDLPath)
	if err != nil {
		return nil, err
	}
	if valRes.HasErrors() {
		return nil, fmt.Errorf("WDL validation failed for %s: %s", prior.WDLPath, valRes.Diagnostics[0].String())
	}
	wdlDoc := valRes.Node.(*grammar.WorkflowDocumentNode)
	pipeline, err := SelectPipeline(wdlDoc, prior.PipelineName, "")
	if err != nil {
		return nil, err
	}

	var procInput ProcessorInput
	if prior.FDLPath != "" {
		buildRes, buildErr := RunBuild(prior.FDLPath, outDir)
		if buildErr != nil {
			return nil, buildErr
		}
		procInput = ProcessorInput{
			SourceArtifact: buildRes.Artifact,
			IR:             buildRes.EngineeringIR,
		}
	} else {
		defaultIR := &ir.EngineeringIR{
			SchemaVersion: "1.0",
			Product:       ir.ProductIR{ID: "prod:workflow_" + wdlDoc.WorkflowName, Name: wdlDoc.WorkflowName},
			Features:      []ir.FeatureIR{},
			Dependencies:  []ir.DependencyEdge{},
		}
		defaultArt, artErr := ir.NewArtifact("EngineeringIR", "v1.0.0", "Engine: fenix.wdl_pipeline_engine@1.0", ir.ArtifactRelations{}, defaultIR)
		if artErr != nil {
			return nil, artErr
		}
		procInput = ProcessorInput{SourceArtifact: defaultArt, IR: defaultIR}
	}
	if decision == "request_changes" {
		procInput.HumanFeedback = opts.Comment
	}

	k := kernel.NewKernel()
	if err := k.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize kernel: %w", err)
	}
	defer k.Shutdown(ctx)

	gateHandler := SuspendOnGateHandler
	if opts.AutoApproveNext {
		gateHandler = AutoApproveGateHandler
	}

	reg := NewProcessorRegistry(k, opts.Provider)
	agentList, _ := agents.LoadLayeredAgents(filepath.Join("fenix-system", "agents"), filepath.Join(filepath.Dir(prior.WDLPath), ".fenix", "agents"))
	policyList, _ := policies.LoadLayeredPolicies(filepath.Join("fenix-system", "policies"), filepath.Join(filepath.Dir(prior.WDLPath), ".fenix", "policies"))
	policyResolver, _, _ := policies.NewPolicyResolver("fenix-system")
	engine := NewWDLEngine(k, reg, gateHandler).
		WithOutputDir(outDir).
		WithEventSink(opts.EventSink).
		WithAgents(agentList).
		WithPolicies(policyList).
		WithPolicyResolver(policyResolver).
		WithCodeGenContext(prior.FDLPath, opts.Provider)

	report, runErr := engine.executePipelineWithState(ctx, wdlDoc.WorkflowName, pipeline, procInput, &prior)
	if report != nil {
		persistWorkflowReport(outDir, procInput.SourceArtifact, report)
	}
	return report, runErr
}

func persistWorkflowReport(outDir string, sourceArt *ir.EngineeringArtifact, report *WorkflowRunReport) {
	deps := []string{}
	if sourceArt != nil && sourceArt.ID != "" {
		deps = append(deps, sourceArt.ID)
	}
	if art, artErr := ir.NewArtifact(
		"WorkflowRunReport",
		"v1.0.0",
		"Engine: fenix.wdl_pipeline_engine@1.0",
		ir.ArtifactRelations{DependsOn: deps},
		report,
	); artErr == nil {
		if p, wErr := ir.WriteArtifact(outDir, "workflow-run.json", art); wErr == nil {
			report.ArtifactPath = p
		}
	}
}

func isCodeEmissionProcessor(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "backendprocessor" || n == "developmentprocessor"
}

func isTestExecutionProcessor(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "testprocessor" || n == "qaprocessor"
}

func findAutoTestFailure(evidences []validators.ValidationEvidence) (string, bool) {
	for _, ev := range evidences {
		if ev.ValidatorID == "AutoTestSuiteValidator" && ev.Status == validators.StatusFail {
			return ev.Reason, true
		}
	}
	return "", false
}
