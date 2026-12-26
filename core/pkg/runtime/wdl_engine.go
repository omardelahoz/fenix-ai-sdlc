package runtime

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/parser"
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
	ProcessorName string        `json:"processor_name"`
	Status        string        `json:"status"`
	Attempts      int           `json:"attempts"`
	ArtifactID    string        `json:"artifact_id,omitempty"`
	PackageID     string        `json:"package_id,omitempty"`
	Duration      time.Duration `json:"duration"`
	Error         string        `json:"error,omitempty"`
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

// WorkflowRunReport summarizes a full WDL pipeline execution.
type WorkflowRunReport struct {
	WorkflowName string                 `json:"workflow_name"`
	PipelineName string                 `json:"pipeline_name"`
	Status       string                 `json:"status"` // Completed, Suspended, Failed
	StartedAt    time.Time              `json:"started_at"`
	CompletedAt  time.Time              `json:"completed_at"`
	Duration     time.Duration          `json:"duration"`
	Stages       []StageExecutionRecord `json:"stages"`
	ArtifactPath string                 `json:"artifact_path,omitempty"`
}

// WDLEngine orchestrates WDL Workflows, Pipelines (DAG), and Stages (Fan-Out / Gates) per SPEC-103.
type WDLEngine struct {
	kernel      *kernel.FenixKernel
	registry    *ProcessorRegistry
	gateHandler GateHandler
}

// NewWDLEngine creates a new WDL Pipeline Engine.
func NewWDLEngine(k *kernel.FenixKernel, registry *ProcessorRegistry, gateHandler GateHandler) *WDLEngine {
	if gateHandler == nil {
		gateHandler = AutoApproveGateHandler
	}
	return &WDLEngine{
		kernel:      k,
		registry:    registry,
		gateHandler: gateHandler,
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
	start := time.Now()
	report := &WorkflowRunReport{
		WorkflowName: workflowName,
		PipelineName: pipeline.Name,
		Status:       "Running",
		StartedAt:    start.UTC(),
	}

	order, err := topologicalOrder(pipeline.Stages)
	if err != nil {
		report.Status = "Failed"
		report.CompletedAt = time.Now().UTC()
		report.Duration = time.Since(start)
		return report, err
	}

	for _, stage := range order {
		stageRec, stageErr := e.executeStage(ctx, stage, input)
		report.Stages = append(report.Stages, stageRec)

		if stageErr != nil {
			report.Status = "Failed"
			report.CompletedAt = time.Now().UTC()
			report.Duration = time.Since(start)
			return report, stageErr
		}

		if stageRec.Status == "Suspended" {
			report.Status = "Suspended"
			report.CompletedAt = time.Now().UTC()
			report.Duration = time.Since(start)
			return report, nil
		}
	}

	report.Status = "Completed"
	report.CompletedAt = time.Now().UTC()
	report.Duration = time.Since(start)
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
		ProcessorName: procNode.Name,
		Attempts:      attempts,
		Duration:      time.Since(start),
	}

	if lastErr != nil {
		rec.Status = "Failed"
		rec.Error = lastErr.Error()
		return rec, lastErr
	}

	rec.Status = "Completed"
	if lastOut != nil {
		if lastOut.Artifact != nil {
			rec.ArtifactID = lastOut.Artifact.ID
		}
		if lastOut.Handle != nil {
			rec.PackageID = lastOut.Handle.PackageID
		}
	}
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
	engine := NewWDLEngine(k, reg, opts.GateHandler)

	report, runErr := engine.ExecutePipeline(ctx, wdlDoc.WorkflowName, pipeline, procInput)

	// Persist pipeline snapshot artifact even if suspended/completed.
	if report != nil {
		deps := []string{}
		if procInput.SourceArtifact != nil {
			deps = append(deps, procInput.SourceArtifact.ID)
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

	return report, runErr
}
