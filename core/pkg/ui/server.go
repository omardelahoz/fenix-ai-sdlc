package ui

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/brownfield"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/clarification"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/config"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/envcheck"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/host"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/policies"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/storage"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/tools"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/wizard"
)

//go:embed static/*
var staticFiles embed.FS

// ProviderResolver resolves a provider name & model into a concrete AIProvider.
type ProviderResolver func(name, model string) (contracts.AIProvider, error)

// LiveEvent is broadcast to connected browsers via Server-Sent Events (ADR-0019).
type LiveEvent struct {
	Type      string         `json:"type"`
	Timestamp time.Time      `json:"timestamp"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// Server serves the Fénix Mission Control Web Dashboard and REST/SSE APIs.
type Server struct {
	workspaceDir string
	agentsDir    string
	artifactsDir string
	resolveProv  ProviderResolver
	db           *storage.Store

	mu                   sync.RWMutex
	activeProjectID      string
	lastReport           *runtime.WorkflowRunReport
	lastCodeGen          *runtime.CodeGenResult
	lastPreflight        *envcheck.PreflightReport
	activePlan           *runtime.OrchestratorPlan
	toolLog              []tools.ToolExecutionRecord
	pendingClarification *clarification.Session
	running              bool
	runCancel            context.CancelFunc
	runStartedAt         time.Time
	activeStage     string
	activeProc      string
	activeRequestID string
	defaultProvider string
	autoApprove     bool
	feed            []LiveEvent
	sseClients      map[chan LiveEvent]struct{}
}

// NewServer constructs a Mission Control UI server backed by SQLite (~/.fenix/fenix.db).
func NewServer(workspaceDir, agentsDir, artifactsDir string, resolver ProviderResolver) *Server {
	isDefaultArtifacts := artifactsDir == "" || artifactsDir == filepath.Join("_fenix", "artifacts")
	if workspaceDir == "" {
		workspaceDir = "fenix-examples"
	}
	if agentsDir == "" {
		agentsDir = filepath.Join("fenix-system", "agents")
	}
	if artifactsDir == "" {
		artifactsDir = filepath.Join("_fenix", "artifacts")
	}
	if resolver == nil {
		resolver = func(name, model string) (contracts.AIProvider, error) {
			return runtime.NewDryRunProvider(), nil
		}
	}

	dbPath := storage.DefaultDBPath()
	if !isDefaultArtifacts {
		dbPath = filepath.Join(filepath.Dir(artifactsDir), "fenix.db")
	}
	db, _ := storage.Open(dbPath)

	s := &Server{
		workspaceDir: workspaceDir,
		agentsDir:    agentsDir,
		artifactsDir: artifactsDir,
		resolveProv:  resolver,
		db:           db,
		sseClients:   make(map[chan LiveEvent]struct{}),
	}

	if s.db != nil {
		if savedID, ok := s.db.GetSetting("active_project_id"); ok && savedID != "" {
			if p, err := s.db.GetProject(savedID); err == nil && p != nil {
				s.activeProjectID = p.ID
				s.workspaceDir = p.RootPath
				s.artifactsDir = filepath.Join(p.RootPath, "_fenix", "artifacts")
			}
		}
		if s.activeProjectID == "" {
			if p, err := s.db.UpsertProject(filepath.Base(workspaceDir), workspaceDir, "Workspace inicial"); err == nil && p != nil {
				s.activeProjectID = p.ID
			}
		}
		if defProv, ok := s.db.GetSetting("default_provider"); ok {
			s.defaultProvider = defProv
		}
		if autoStr, ok := s.db.GetSetting("auto_approve"); ok && autoStr == "true" {
			s.autoApprove = true
		}
	}

	envcheck.RefreshProcessPath()
	s.loadExistingReport()
	s.loadExistingPlan()
	if pend, err := clarification.LoadPending(filepath.Dir(s.artifactsDir)); err == nil {
		s.pendingClarification = pend
	}
	return s
}

// Close releases the underlying SQLite database connection.
func (s *Server) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// Handler returns the HTTP router (usable both by ListenAndServe and httptest.NewServer).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(staticFiles, "static")

	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/events", s.handleSSE)
	mux.HandleFunc("/api/emit", s.handleEmit)
	mux.HandleFunc("/api/approve", s.handleApprove)
	mux.HandleFunc("/api/generate", s.handleGenerate)
	mux.HandleFunc("/api/artifact", s.handleArtifact)
	mux.HandleFunc("/api/projects", s.handleProjects)
	mux.HandleFunc("/api/projects/select", s.handleProjectSelect)
	mux.HandleFunc("/api/agents", s.handleAgents)
	mux.HandleFunc("/api/agents/detail", s.handleAgentDetail)
	mux.HandleFunc("/api/agents/file", s.handleAgentFileSave)
	mux.HandleFunc("/api/agents/toggle", s.handleAgentToggle)
	mux.HandleFunc("/api/policies", s.handlePolicies)
	mux.HandleFunc("/api/policies/detail", s.handlePolicyDetail)
	mux.HandleFunc("/api/policies/file", s.handlePolicyFileSave)
	mux.HandleFunc("/api/requests", s.handleRequests)
	mux.HandleFunc("/api/clarifications/answer", s.handleClarificationAnswer)
	mux.HandleFunc("/api/history", s.handleHistory)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/envcheck", s.handleEnvCheck)
	mux.HandleFunc("/api/envcheck/note", s.handleEnvCheckNote)
	mux.HandleFunc("/api/orchestrate", s.handleOrchestrate)
	mux.HandleFunc("/api/orchestrate/resume", s.handleOrchestrateResume)
	mux.HandleFunc("/api/orchestrate/cancel", s.handleOrchestrateCancel)
	mux.HandleFunc("/api/integrations/azuredevops", s.handleAzureDevOpsConfig)
	mux.HandleFunc("/api/integrations/azuredevops/test", s.handleAzureDevOpsTest)

	return mux
}

func (s *Server) broadcast(evType string, payload map[string]any) {
	ev := LiveEvent{
		Type:      evType,
		Timestamp: time.Now().UTC(),
		Payload:   payload,
	}

	s.mu.Lock()
	switch evType {
	case "stage.started":
		if st, ok := payload["stage"].(string); ok {
			s.activeStage = st
			s.upsertLiveStageLocked(st, "Running")
		}
	case "stage.completed":
		if st, ok := payload["stage"].(string); ok {
			s.upsertLiveStageLocked(st, "Completed")
		}
	case "stage.failed":
		if st, ok := payload["stage"].(string); ok {
			s.upsertLiveStageLocked(st, "Failed")
		}
		s.activeStage = ""
		s.activeProc = ""
	case "processor.started":
		if p, ok := payload["processor"].(string); ok {
			s.activeProc = p
			ag, _ := payload["agent"].(string)
			s.upsertLiveProcessorLocked(s.activeStage, p, ag, "Running", "", "")
		}
	case "processor.completed":
		if p, ok := payload["processor"].(string); ok {
			deliv, _ := payload["deliverable"].(string)
			s.upsertLiveProcessorLocked(s.activeStage, p, "", "Completed", "", deliv)
		}
		s.activeProc = ""
	case "processor.failed":
		p, _ := payload["processor"].(string)
		errMsg, _ := payload["error"].(string)
		if p != "" {
			s.upsertLiveProcessorLocked(s.activeStage, p, "", "Failed", errMsg, "")
		}
		s.activeProc = ""
	case "gate.suspended":
		if st, ok := payload["stage"].(string); ok {
			s.upsertLiveStageLocked(st, "Suspended")
		}
		s.activeStage = ""
		s.activeProc = ""
	case "gate.rejected":
		if st, ok := payload["stage"].(string); ok {
			s.upsertLiveStageLocked(st, "Rejected")
		}
		s.activeStage = ""
		s.activeProc = ""
	case "workflow.completed", "workflow.failed":
		s.activeStage = ""
		s.activeProc = ""
	}

	s.feed = append(s.feed, ev)
	if len(s.feed) > 100 {
		s.feed = s.feed[len(s.feed)-100:]
	}
	for ch := range s.sseClients {
		select {
		case ch <- ev:
		default:
		}
	}
	s.mu.Unlock()
}

func (s *Server) upsertLiveStageLocked(stageName, status string) {
	if stageName == "" {
		return
	}
	if s.lastReport == nil {
		s.lastReport = &runtime.WorkflowRunReport{Status: "Running"}
	}
	for i := range s.lastReport.Stages {
		if s.lastReport.Stages[i].StageName == stageName {
			s.lastReport.Stages[i].Status = status
			return
		}
	}
	s.lastReport.Stages = append(s.lastReport.Stages, runtime.StageExecutionRecord{
		StageName: stageName,
		Status:    status,
	})
}

func (s *Server) upsertLiveProcessorLocked(stageName, procName, agentID, status, errMsg, deliverable string) {
	if stageName == "" || procName == "" {
		return
	}
	s.upsertLiveStageLocked(stageName, "Running")
	for i := range s.lastReport.Stages {
		if s.lastReport.Stages[i].StageName != stageName {
			continue
		}
		for j := range s.lastReport.Stages[i].Processors {
			if s.lastReport.Stages[i].Processors[j].ProcessorName == procName {
				s.lastReport.Stages[i].Processors[j].Status = status
				if agentID != "" {
					s.lastReport.Stages[i].Processors[j].AgentID = agentID
				}
				if errMsg != "" {
					s.lastReport.Stages[i].Processors[j].Error = errMsg
				}
				if deliverable != "" {
					s.lastReport.Stages[i].Processors[j].DeliverableFile = deliverable
				}
				return
			}
		}
		s.lastReport.Stages[i].Processors = append(s.lastReport.Stages[i].Processors, runtime.ProcessorExecutionRecord{
			ProcessorName:   procName,
			AgentID:         agentID,
			Status:          status,
			DeliverableFile: deliverable,
			Error:           errMsg,
		})
		return
	}
}

func (s *Server) loadExistingReport() {
	path := filepath.Join(s.artifactsDir, "workflow-run.json")
	art, err := ir.ReadArtifact(path)
	if err != nil {
		return
	}
	raw, err := json.Marshal(art.Payload)
	if err != nil {
		return
	}
	var rep runtime.WorkflowRunReport
	if json.Unmarshal(raw, &rep) == nil {
		rep.ArtifactPath = path
		s.lastReport = &rep
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	wsDir := s.workspaceDir
	activeProjID := s.activeProjectID
	rep := s.lastReport
	codeGen := s.lastCodeGen
	preflight := s.lastPreflight
	orchPlan := s.activePlan
	toolLogCopy := append([]tools.ToolExecutionRecord(nil), s.toolLog...)
	pendingClar := s.pendingClarification
	running := s.running
	runStartedAt := s.runStartedAt
	activeStage := s.activeStage
	activeProc := s.activeProc
	activeReqID := s.activeRequestID
	defProv := s.defaultProvider
	autoApp := s.autoApprove
	feedCopy := append([]LiveEvent(nil), s.feed...)
	s.mu.RUnlock()

	ws, wsErr := host.LoadWorkspace(wsDir)
	repoCtx, _ := brownfield.ScanRepository(wsDir)
	agentList, _ := agents.LoadLayeredAgents(s.agentsDir, filepath.Join(wsDir, ".fenix", "agents"))
	policyList, _ := policies.LoadLayeredPolicies(filepath.Join("fenix-system", "policies"), filepath.Join(wsDir, ".fenix", "policies"))
	manifestSHA := ""
	if _, repVal, err := policies.NewPolicyResolver("fenix-system"); err == nil && repVal != nil {
		manifestSHA = repVal.ManifestSHA256
	}
	activeProv, activeModel, provSource := config.ResolveProviderName("", "")

	var projectsList []storage.Project
	var reqsCopy []storage.RequestRecord
	var histCopy []storage.ExecutionRecord
	var appCopy []storage.ApprovalRecord
	dbPath := ""
	if s.db != nil {
		dbPath = s.db.Path()
		projectsList, _ = s.db.ListProjects()
		reqsCopy, _ = s.db.ListRequests(activeProjID)
		histCopy, _ = s.db.ListExecutions(activeProjID, 50)
		appCopy, _ = s.db.ListApprovals("", 50)
	}

	if defProv != "" {
		activeProv = defProv
		provSource = "dashboard-config"
	}

	var activeReq *storage.RequestRecord
	for i := range reqsCopy {
		if reqsCopy[i].ID == activeReqID {
			rCopy := reqsCopy[i]
			activeReq = &rCopy
			break
		}
	}

	activeProjects := len(projectsList)
	wsSummary := map[string]any{"dir": wsDir}
	if wsErr == nil && ws != nil {
		if activeProjects == 0 {
			activeProjects = len(ws.FDLFiles)
		}
		wsSummary = map[string]any{
			"dir":           ws.RootDir,
			"version_token": ws.VersionToken,
			"fdl_files":     ws.FDLFiles,
			"wdl_files":     ws.WDLFiles,
			"pmf_files":     ws.PMFFiles,
			"events":        ws.EventNames(),
			"triggers":      ws.Triggers,
			"valid":         !ws.Validation.HasErrors(),
			"symbols":       ws.Validation.SymbolCount,
			"bindings":      ws.Validation.BindingCount,
		}
	} else if wsErr != nil {
		wsSummary["error"] = wsErr.Error()
	}

	pendingApprovals := 0
	if rep != nil && rep.Status == "Suspended" && rep.PendingGate != nil {
		pendingApprovals = 1
	}
	completedDeliveries := 0
	for _, h := range histCopy {
		if h.Status == "Completed" {
			completedDeliveries++
		}
	}
	if completedDeliveries == 0 && rep != nil && rep.Status == "Completed" {
		completedDeliveries = 1
	}
	runningCount := 0
	if running {
		runningCount = 1
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"workspace":           wsSummary,
		"repo_context":        repoCtx,
		"db_path":             dbPath,
		"active_project_id":   activeProjID,
		"projects":            projectsList,
		"providers":           config.DetectProviders(),
		"active_provider":     activeProv,
		"active_model":        activeModel,
		"provider_source":     provSource,
		"auto_approve":        autoApp,
		"permissions":         s.loadProjectPermissions(activeProjID),
		"board_config":        s.sanitizedBoardConfig(activeProjID),
		"agents":              agentList,
		"policies":            policyList,
		"policy_manifest_sha": manifestSHA,
		"running":             running,
		"run_started_at":      runStartedAt,
		"active_stage":        activeStage,
		"active_proc":         activeProc,
		"active_request":      activeReq,
		"requests":            reqsCopy,
		"history":             histCopy,
		"approvals":           appCopy,
		"kpis": map[string]int{
			"active_projects":      activeProjects,
			"running_count":        runningCount,
			"pending_approvals":    pendingApprovals,
			"completed_deliveries": completedDeliveries,
		},
		"last_report":           rep,
		"last_codegen":          codeGen,
		"preflight":             preflight,
		"orchestrator_plan":     orchPlan,
		"tool_log":              toolLogCopy,
		"pending_clarification": pendingClar,
		"feed":                  feedCopy,
		"artifacts":    s.listArtifacts(),
	})
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan LiveEvent, 32)
	s.mu.Lock()
	s.sseClients[ch] = struct{}{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.sseClients, ch)
		s.mu.Unlock()
	}()

	fmt.Fprintf(w, "event: connected\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case ev := <-ch:
			data, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

func (s *Server) handleEmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Event             string `json:"event"`
		FDLPath           string `json:"fdl_path"`
		Provider          string `json:"provider"`
		Model             string `json:"model"`
		AutoApprove       bool   `json:"auto_approve"`
		SkipClarification bool   `json:"skip_clarification"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if req.Event == "" {
		req.Event = "ProductUpdated"
	}

	prov, err := s.resolveProv(req.Provider, req.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	ch, err := s.ensureCompilerHost(s.workspaceDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Auto-fallback to the workspace's first registered WDL event if req.Event is not declared.
	if avail := ch.Workspace.EventNames(); len(avail) > 0 {
		matched := false
		for _, ev := range avail {
			if strings.EqualFold(ev, req.Event) {
				req.Event = ev
				matched = true
				break
			}
		}
		if !matched {
			req.Event = avail[0]
		}
	}
	if req.FDLPath == "" && len(ch.Workspace.FDLFiles) > 0 {
		req.FDLPath = ch.Workspace.FDLFiles[0]
	}

	// Check if clarification (stack, platform, database, etc.) is needed before starting a direct run.
	if !req.SkipClarification {
		decisionsPath := filepath.Join(s.artifactsDir, "clarification-decisions.md")
		if _, statErr := os.Stat(decisionsPath); os.IsNotExist(statErr) {
			projName := filepath.Base(s.workspaceDir)
			projDesc := ""
			if s.db != nil {
				if p, pErr := s.db.FindProjectByPath(s.workspaceDir); pErr == nil && p != nil {
					if p.Name != "" {
						projName = p.Name
					}
					projDesc = p.Description
				}
			}
			if rawSpec, rErr := os.ReadFile(filepath.Join(s.workspaceDir, "PROJECT_SPEC.md")); rErr == nil && len(rawSpec) > 0 {
				projDesc = string(rawSpec)
			}
			repoCtx, _ := brownfield.ScanRepository(s.workspaceDir)
			isBF := repoCtx != nil && repoCtx.IsBrownfield
			var stacks []string
			if repoCtx != nil {
				stacks = repoCtx.Stacks
			}
			if clarSess, needed := clarification.AssessRequest(clarification.AssessInput{
				ProjectName:  projName,
				FDLPath:      req.FDLPath,
				EventName:    req.Event,
				Title:        projName,
				Description:  projDesc,
				IsBrownfield: isBF,
				KnownStacks:  stacks,
			}); needed {
				s.mu.Lock()
				_ = clarification.SavePending(filepath.Dir(s.artifactsDir), clarSess)
				s.pendingClarification = clarSess
				s.mu.Unlock()
				s.broadcast("clarification.requested", map[string]any{
					"project":   projName,
					"questions": len(clarSess.Questions),
				})
				writeJSON(w, http.StatusAccepted, map[string]any{
					"status":        "awaiting_clarification",
					"clarification": clarSess,
				})
				return
			}
		}
	}

	gateHandler := runtime.SuspendOnGateHandler
	if req.AutoApprove {
		gateHandler = runtime.AutoApproveGateHandler
	}

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a pipeline execution is already running"})
		return
	}
	s.running = true
	s.runStartedAt = time.Now().UTC()
	s.lastReport = &runtime.WorkflowRunReport{
		Status: "Running",
		Stages: []runtime.StageExecutionRecord{},
	}
	s.mu.Unlock()

	s.runPipelineInBackground(ch, req.Event, req.FDLPath, prov, gateHandler, "")

	writeJSON(w, http.StatusAccepted, map[string]string{
		"status":   "started",
		"event":    req.Event,
		"provider": prov.ProviderName(),
	})
}

func (s *Server) runPipelineInBackground(
	ch *host.CompilerHost,
	eventName, fdlPath string,
	prov contracts.AIProvider,
	gateHandler runtime.GateHandler,
	requestID string,
) {
	started := time.Now().UTC()
	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}()

		s.broadcast("workflow.started", map[string]any{
			"event":      eventName,
			"provider":   prov.ProviderName(),
			"request_id": requestID,
		})

		reports, runErr := ch.Emit(context.Background(), eventName, host.EmitOptions{
			FDLPath:     fdlPath,
			OutDir:      s.artifactsDir,
			Provider:    prov,
			GateHandler: gateHandler,
			EventSink:   s.broadcast,
		})
		var finalRep *runtime.WorkflowRunReport
		if len(reports) > 0 {
			finalRep = reports[len(reports)-1]
			s.mu.Lock()
			s.lastReport = finalRep
			s.mu.Unlock()
		}
		if runErr != nil {
			s.broadcast("workflow.failed", map[string]any{"error": runErr.Error()})
		}
		s.recordRunOutcome(requestID, fdlPath, prov.ProviderName(), started, finalRep, runErr)
		s.broadcast("status.refresh", map[string]any{"event": eventName, "request_id": requestID})
	}()
}

func (s *Server) recordRunOutcome(requestID, fdlPath, provName string, started time.Time, rep *runtime.WorkflowRunReport, runErr error) {
	status := "Completed"
	stagesTotal, stagesDone := 0, 0
	genDir := ""
	genCount := 0
	manifestSHA := ""
	if rep != nil {
		status = rep.Status
		stagesTotal = len(rep.Stages)
		for _, st := range rep.Stages {
			if st.Status == "Completed" {
				stagesDone++
			}
			for _, pr := range st.Processors {
				if pr.PolicyManifestSHA != "" && manifestSHA == "" {
					manifestSHA = pr.PolicyManifestSHA
				}
			}
		}
		genDir = rep.GeneratedDir
		genCount = len(rep.GeneratedFiles)
	} else if runErr != nil {
		status = "Failed"
	}

	s.mu.RLock()
	activeProjID := s.activeProjectID
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	projName := strings.TrimSuffix(filepath.Base(fdlPath), filepath.Ext(fdlPath))
	if projName == "" || projName == "." {
		projName = filepath.Base(wsDir)
	}

	if s.db == nil || activeProjID == "" {
		return
	}

	reqTitle := ""
	if requestID != "" {
		if reqs, err := s.db.ListRequests(""); err == nil {
			for _, r := range reqs {
				if r.ID == requestID {
					reqTitle = r.Title
					break
				}
			}
		}
		reqStatus := "failed"
		switch status {
		case "Suspended":
			reqStatus = "awaiting_approval"
		case "Completed":
			reqStatus = "completed"
		case "Rejected":
			reqStatus = "rejected"
		}
		_ = s.db.UpdateRequestStatus(requestID, reqStatus)
	}

	errMsg := ""
	if runErr != nil {
		errMsg = runErr.Error()
	} else if rep != nil {
		for _, st := range rep.Stages {
			for _, pr := range st.Processors {
				if pr.Error != "" {
					errMsg = pr.Error
					break
				}
			}
		}
	}

	_ = s.db.RecordExecution(storage.ExecutionRecord{
		RunID:             fmt.Sprintf("RUN-%d", time.Now().UnixNano()),
		ProjectID:         activeProjID,
		RequestID:         requestID,
		RequestTitle:      reqTitle,
		ProjectName:       projName,
		Provider:          provName,
		Status:            status,
		StagesTotal:       stagesTotal,
		StagesCompleted:   stagesDone,
		GeneratedDir:      genDir,
		GeneratedCount:    genCount,
		PolicyManifestSHA: manifestSHA,
		StartedAt:         started,
		CompletedAt:       time.Now().UTC(),
		Duration:          time.Since(started).Round(time.Millisecond).String(),
		ErrorMessage:      errMsg,
	})
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "sqlite store unavailable"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		list, err := s.db.ListProjects()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.mu.RLock()
		activeID := s.activeProjectID
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"projects":          list,
			"active_project_id": activeID,
		})
		return

	case http.MethodPost:
		var body struct {
			Name        string `json:"name"`
			RootPath    string `json:"root_path"`
			Description string `json:"description"`
			Create      bool   `json:"create"`
			Stack       string `json:"stack"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(body.RootPath) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "root_path is required"})
			return
		}
		absPath, err := filepath.Abs(filepath.Clean(body.RootPath))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		// Auto-scaffold product.fdl + workflow.wdl if the folder is new or has no Fénix specs yet.
		if body.Create || !hasFenixSpecs(absPath) {
			if err := os.MkdirAll(absPath, 0o755); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			projName := strings.TrimSpace(body.Name)
			if projName == "" {
				projName = filepath.Base(absPath)
			}
			desc := strings.TrimSpace(body.Description)
			if desc == "" {
				desc = projName + " product"
			}
			if _, wErr := wizard.CreateProject(r.Context(), wizard.NewProjectOptions{
				Name: projName,
				Dir:  absPath,
				Idea: desc,
			}); wErr != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("failed to initialize project specs: %v", wErr)})
				return
			}
		}

		proj, err := s.db.UpsertProject(body.Name, absPath, body.Description)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		s.switchActiveProject(proj)
		respPayload := map[string]any{"project": proj}
		if body.Create {
			fdlPath := filepath.Join(absPath, "product.fdl")
			eventName := "ProductUpdated"
			if ws, wsErr := host.LoadWorkspace(absPath); wsErr == nil && ws != nil {
				if len(ws.FDLFiles) > 0 {
					fdlPath = ws.FDLFiles[0]
				}
				if evs := ws.EventNames(); len(evs) > 0 {
					eventName = evs[0]
				}
			}
			repoCtx, _ := brownfield.ScanRepository(absPath)
			isBF := repoCtx != nil && repoCtx.IsBrownfield
			var stacks []string
			if repoCtx != nil {
				stacks = repoCtx.Stacks
			}
			if clarSess, needed := clarification.AssessRequest(clarification.AssessInput{
				ProjectName:  proj.Name,
				FDLPath:      fdlPath,
				EventName:    eventName,
				Title:        proj.Name,
				Description:  proj.Description,
				IsBrownfield: isBF,
				KnownStacks:  stacks,
			}); needed {
				s.mu.Lock()
				_ = clarification.SavePending(filepath.Dir(s.artifactsDir), clarSess)
				s.pendingClarification = clarSess
				s.mu.Unlock()
				s.broadcast("clarification.requested", map[string]any{
					"project":   proj.Name,
					"questions": len(clarSess.Questions),
				})
				respPayload["clarification"] = clarSess
			}
		}
		writeJSON(w, http.StatusCreated, respPayload)
		return

	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id query param is required"})
			return
		}
		if err := s.db.RemoveProject(id); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		s.broadcast("project.removed", map[string]any{"id": id})
		writeJSON(w, http.StatusOK, map[string]string{"status": "removed", "id": id})
		return

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleProjectSelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.db == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "sqlite store unavailable"})
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.ID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project id is required"})
		return
	}
	proj, err := s.db.GetProject(body.ID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found"})
		return
	}
	s.switchActiveProject(proj)
	writeJSON(w, http.StatusOK, map[string]any{"project": proj})
}

func (s *Server) switchActiveProject(proj *storage.Project) {
	if proj == nil {
		return
	}
	s.mu.Lock()
	s.activeProjectID = proj.ID
	s.workspaceDir = proj.RootPath
	s.artifactsDir = filepath.Join(proj.RootPath, "_fenix", "artifacts")
	s.lastReport = nil
	s.lastCodeGen = nil
	s.pendingClarification = nil
	s.mu.Unlock()

	if s.db != nil {
		_ = s.db.SetSetting("active_project_id", proj.ID)
	}

	envcheck.RefreshProcessPath()
	s.loadExistingReport()
	s.loadExistingPlan()
	if pend, err := clarification.LoadPending(filepath.Dir(s.artifactsDir)); err == nil {
		s.mu.Lock()
		s.pendingClarification = pend
		s.mu.Unlock()
	}
	s.broadcast("project.switched", map[string]any{
		"id":   proj.ID,
		"name": proj.Name,
		"path": proj.RootPath,
	})
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	switch r.Method {
	case http.MethodGet:
		list, _ := agents.LoadLayeredAgents(s.agentsDir, filepath.Join(wsDir, ".fenix", "agents"))
		writeJSON(w, http.StatusOK, map[string]any{"agents": list})
		return

	case http.MethodPost:
		var body struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Role        string `json:"role"`
			Level       string `json:"level"`
			Mission     string `json:"mission"`
			Behavior    string `json:"behavior"`
			Skills      string `json:"skills"`
			Constraints string `json:"constraints"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(body.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "agent name is required"})
			return
		}
		id := strings.ToLower(strings.TrimSpace(body.ID))
		if id == "" {
			id = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(body.Name)), " ", "-")
		}
		id = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				return r
			}
			return '-'
		}, id)
		id = strings.Trim(id, "-")
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid agent id"})
			return
		}
		if body.Role == "" {
			body.Role = "specialist"
		}
		if body.Level == "" {
			body.Level = "specialist"
		}
		if body.Mission == "" {
			body.Mission = "Deliver high-quality artifacts aligned with project standards."
		}

		agentDir := filepath.Join(wsDir, ".fenix", "agents", id)
		if err := os.MkdirAll(agentDir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		forbiddenLines := ""
		for _, line := range strings.Split(body.Constraints, ",") {
			if t := strings.TrimSpace(line); t != "" {
				forbiddenLines += "    - " + t + "\n"
			}
		}
		if forbiddenLines == "" {
			forbiddenLines = "    - SkipValidation\n"
		}

		agentMD := fmt.Sprintf(`---
id: %s
name: %s
version: 1.0.0
role: %s
level: %s
owner: Workspace Team
description: >
  %s
mission: >
  %s
priority: normal
tags:
  - %s
  - custom
constraints:
  forbidden:
%s---

# %s

%s
`, id, body.Name, body.Role, body.Level, body.Mission, body.Mission, body.Role, forbiddenLines, body.Name, body.Mission)

		behaviorMD := "# System Prompt\n\n" + strings.TrimSpace(body.Behavior) + "\n"
		if strings.TrimSpace(body.Behavior) == "" {
			behaviorMD = fmt.Sprintf("# System Prompt\n\nYou are %s (%s). %s\n", body.Name, body.Role, body.Mission)
		}
		skillsMD := "---\nskills:\n"
		for _, sk := range strings.Split(body.Skills, ",") {
			if t := strings.TrimSpace(sk); t != "" {
				skillsMD += "  - " + t + "\n"
			}
		}
		if skillsMD == "---\nskills:\n" {
			skillsMD += "  - AnalyzeContext\n  - ProduceDeliverable\n"
		}
		skillsMD += "---\n"

		files := map[string]string{
			"agent.md":      agentMD,
			"behavior.md":   behaviorMD,
			"skills.md":     skillsMD,
			"checklist.md":  fmt.Sprintf("# %s Checklist\n\n- [ ] Requirements verified\n- [ ] Outputs complete\n", body.Name),
			"validators.md": "---\nvalidators:\n  after:\n    - DeliverableExistsValidator\n---\n",
			"examples.md":   fmt.Sprintf("# %s Examples\n\nAdd concrete examples of expected outputs here.\n", body.Name),
		}
		for fname, content := range files {
			if err := os.WriteFile(filepath.Join(agentDir, fname), []byte(content), 0o644); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}

		s.broadcast("agent.created", map[string]any{"id": id, "name": body.Name, "dir": agentDir})
		writeJSON(w, http.StatusCreated, map[string]any{"status": "created", "id": id, "path": agentDir})
		return

	case http.MethodDelete:
		id := filepath.Base(strings.TrimSpace(r.URL.Query().Get("id")))
		if id == "" || id == "." || strings.Contains(id, "..") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid agent id"})
			return
		}
		projAgentDir := filepath.Join(wsDir, ".fenix", "agents", id)
		if _, err := os.Stat(projAgentDir); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only project/custom agents in .fenix/agents/ can be deleted; base system agents can be disabled instead"})
			return
		}
		if err := os.RemoveAll(projAgentDir); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.broadcast("agent.deleted", map[string]any{"id": id})
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
		return

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleAgentDetail(w http.ResponseWriter, r *http.Request) {
	id := filepath.Base(strings.TrimSpace(r.URL.Query().Get("id")))
	if id == "" || id == "." {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	list, _ := agents.LoadLayeredAgents(s.agentsDir, filepath.Join(wsDir, ".fenix", "agents"))
	for _, a := range list {
		if a.ID == id {
			files := map[string]string{}
			for _, fname := range []string{"agent.md", "behavior.md", "skills.md", "checklist.md", "validators.md", "examples.md"} {
				if raw, err := os.ReadFile(filepath.Join(a.SourceDir, fname)); err == nil {
					files[fname] = string(raw)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"agent": a,
				"files": files,
			})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "agent not found"})
}

func (s *Server) handleAgentFileSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID      string `json:"id"`
		File    string `json:"file"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	id := filepath.Base(strings.TrimSpace(body.ID))
	allowedFiles := map[string]bool{
		"agent.md": true, "behavior.md": true, "skills.md": true,
		"checklist.md": true, "validators.md": true, "examples.md": true,
	}
	if id == "" || id == "." || !allowedFiles[body.File] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid agent id or filename"})
		return
	}

	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	projAgentDir := filepath.Join(wsDir, ".fenix", "agents", id)
	if _, err := os.Stat(projAgentDir); os.IsNotExist(err) {
		// Clone base system agent companion files into project layer so edits never mutate fenix-system/agents
		if err := os.MkdirAll(projAgentDir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		sysAgentDir := filepath.Join(s.agentsDir, id)
		for fname := range allowedFiles {
			if raw, rErr := os.ReadFile(filepath.Join(sysAgentDir, fname)); rErr == nil {
				_ = os.WriteFile(filepath.Join(projAgentDir, fname), raw, 0o644)
			}
		}
	}

	if err := os.WriteFile(filepath.Join(projAgentDir, body.File), []byte(body.Content), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	s.broadcast("agent.updated", map[string]any{"id": id, "file": body.File})
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "id": id, "file": body.File})
}

func (s *Server) handleAgentToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID       string `json:"id"`
		Disabled bool   `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.ID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "agent id is required"})
		return
	}
	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	projAgentsDir := filepath.Join(wsDir, ".fenix", "agents")
	if err := agents.SetAgentDisabled(projAgentsDir, body.ID, body.Disabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.broadcast("agent.toggled", map[string]any{"id": body.ID, "disabled": body.Disabled})
	writeJSON(w, http.StatusOK, map[string]any{"id": body.ID, "disabled": body.Disabled})
}

func (s *Server) handlePolicies(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	switch r.Method {
	case http.MethodGet:
		list, _ := policies.LoadLayeredPolicies(filepath.Join("fenix-system", "policies"), filepath.Join(wsDir, ".fenix", "policies"))
		writeJSON(w, http.StatusOK, map[string]any{"policies": list})
		return

	case http.MethodPost:
		var body struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Severity  string `json:"severity"`
			AppliesTo string `json:"applies_to"`
			Content   string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(body.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "policy name is required"})
			return
		}
		id := strings.ToLower(strings.TrimSpace(body.ID))
		if id == "" {
			id = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(body.Name)), " ", "-")
		}
		id = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				return r
			}
			return '-'
		}, id)
		id = strings.Trim(id, "-")
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid policy id"})
			return
		}
		if body.Severity == "" {
			body.Severity = "required"
		}
		rolesYaml := ""
		for _, role := range strings.Split(body.AppliesTo, ",") {
			if t := strings.TrimSpace(role); t != "" {
				rolesYaml += "  - " + t + "\n"
			}
		}
		if rolesYaml == "" {
			rolesYaml = "  - all\n"
		}

		polDir := filepath.Join(wsDir, ".fenix", "policies")
		if err := os.MkdirAll(polDir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		polPath := filepath.Join(polDir, id+".md")
		md := fmt.Sprintf("---\nid: %s\nname: %s\nversion: 1.0.0\nseverity: %s\napplies_to:\n%s---\n\n# %s\n\n%s\n",
			id, body.Name, body.Severity, rolesYaml, body.Name, strings.TrimSpace(body.Content))
		if err := os.WriteFile(polPath, []byte(md), 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		s.broadcast("policy.created", map[string]any{"id": id, "name": body.Name, "path": polPath})
		writeJSON(w, http.StatusCreated, map[string]any{"status": "created", "id": id, "path": polPath})
		return

	case http.MethodDelete:
		id := filepath.Base(strings.TrimSpace(r.URL.Query().Get("id")))
		if id == "" || id == "." || strings.Contains(id, "..") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid policy id"})
			return
		}
		polPath := filepath.Join(wsDir, ".fenix", "policies", id+".md")
		if _, err := os.Stat(polPath); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only project/custom policies can be deleted; base system policies remain intact"})
			return
		}
		if err := os.Remove(polPath); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.broadcast("policy.deleted", map[string]any{"id": id})
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
		return

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handlePolicyDetail(w http.ResponseWriter, r *http.Request) {
	id := filepath.Base(strings.TrimSpace(r.URL.Query().Get("id")))
	if id == "" || id == "." {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	list, _ := policies.LoadLayeredPolicies(filepath.Join("fenix-system", "policies"), filepath.Join(wsDir, ".fenix", "policies"))
	for _, p := range list {
		if p.ID == id {
			raw, _ := os.ReadFile(p.SourceFile)
			writeJSON(w, http.StatusOK, map[string]any{
				"policy":  p,
				"content": string(raw),
			})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "policy not found"})
}

func (s *Server) handlePolicyFileSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID      string `json:"id"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	id := filepath.Base(strings.TrimSpace(body.ID))
	if id == "" || id == "." || strings.Contains(id, "..") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid policy id"})
		return
	}

	s.mu.RLock()
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	// Always save customizations to the project layer (.fenix/policies/) so base SHA-256 catalog stays intact.
	polDir := filepath.Join(wsDir, ".fenix", "policies")
	if err := os.MkdirAll(polDir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	polPath := filepath.Join(polDir, id+".md")
	if err := os.WriteFile(polPath, []byte(body.Content), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.broadcast("policy.updated", map[string]any{"id": id, "path": polPath})
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved", "id": id})
}

func (s *Server) handleRequests(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		var list []storage.RequestRecord
		if s.db != nil {
			list, _ = s.db.ListRequests("")
		}
		writeJSON(w, http.StatusOK, map[string]any{"requests": list})
		return

	case http.MethodPost:
		var body struct {
			FDLPath           string `json:"fdl_path"`
			Type              string `json:"type"`
			Title             string `json:"title"`
			Description       string `json:"description"`
			Priority          string `json:"priority"`
			Provider          string `json:"provider"`
			AutoApprove       *bool  `json:"auto_approve"`
			SkipClarification bool   `json:"skip_clarification"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(body.Title) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title is required"})
			return
		}
		if strings.TrimSpace(body.Type) == "" || strings.EqualFold(body.Type, "auto") {
			body.Type = inferRequestType(body.Title, body.Description)
		}
		if body.Priority == "" {
			body.Priority = "medium"
		}

		s.mu.RLock()
		wsDir := s.workspaceDir
		activeProjID := s.activeProjectID
		s.mu.RUnlock()

		if _, err := s.ensureCompilerHost(wsDir); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		ws, err := host.LoadWorkspace(wsDir)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if body.FDLPath == "" && len(ws.FDLFiles) > 0 {
			body.FDLPath = ws.FDLFiles[0]
		}
		eventName := mapRequestTypeToEvent(body.Type, ws.EventNames())
		projName := strings.TrimSuffix(filepath.Base(body.FDLPath), filepath.Ext(body.FDLPath))
		if projName == "" || projName == "." {
			projName = filepath.Base(wsDir)
		}

		s.mu.Lock()
		if s.running {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]string{"error": "a pipeline execution is already running"})
			return
		}
		provName := body.Provider
		if provName == "" {
			provName = s.defaultProvider
		}
		now := time.Now().UTC()
		seq := 1
		if s.db != nil {
			seq = s.db.CountRequests() + 1
		}
		prefix := "FEAT"
		switch strings.ToLower(body.Type) {
		case "bug":
			prefix = "BUG"
		case "improvement":
			prefix = "IMP"
		case "refactor":
			prefix = "REF"
		}
		reqItem := storage.RequestRecord{
			ID:          fmt.Sprintf("%s-%03d", prefix, seq),
			ProjectID:   activeProjID,
			ProjectName: projName,
			FDLPath:     body.FDLPath,
			Type:        body.Type,
			Title:       strings.TrimSpace(body.Title),
			Description: strings.TrimSpace(body.Description),
			Priority:    body.Priority,
			EventName:   eventName,
			Status:      "running",
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if s.db != nil && activeProjID != "" {
			_ = s.db.CreateRequest(reqItem)
		}
		s.activeRequestID = reqItem.ID

		// Check if clarification is needed before starting the pipeline (ADR-0017).
		if !body.SkipClarification {
			repoCtx, _ := brownfield.ScanRepository(wsDir)
			isBF := repoCtx != nil && repoCtx.IsBrownfield
			var stacks []string
			if repoCtx != nil {
				stacks = repoCtx.Stacks
			}
			if clarSess, needed := clarification.AssessRequest(clarification.AssessInput{
				RequestID:    reqItem.ID,
				ProjectName:  projName,
				FDLPath:      body.FDLPath,
				EventName:    eventName,
				Title:        reqItem.Title,
				Description:  reqItem.Description,
				IsBrownfield: isBF,
				KnownStacks:  stacks,
			}); needed {
				reqItem.Status = "awaiting_clarification"
				if s.db != nil {
					_ = s.db.UpdateRequestStatus(reqItem.ID, "awaiting_clarification")
				}
				_ = clarification.SavePending(filepath.Dir(s.artifactsDir), clarSess)
				s.pendingClarification = clarSess
				s.mu.Unlock()

				s.broadcast("clarification.requested", map[string]any{
					"request_id": reqItem.ID,
					"questions":  len(clarSess.Questions),
				})
				writeJSON(w, http.StatusAccepted, map[string]any{
					"status":        "awaiting_clarification",
					"request":       reqItem,
					"clarification": clarSess,
				})
				return
			}
		}

		s.mu.Unlock()

		plan, err := s.startOrchestratorForRequest(r.Context(), runtime.OrchestrateRequest{
			ProjectName:     projName,
			ProjectRoot:     wsDir,
			RequestType:     reqItem.Type,
			Title:           reqItem.Title,
			Description:     reqItem.Description,
			CreateGitBranch: true,
		}, provName)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, http.StatusAccepted, map[string]any{
			"status":  "started",
			"request": reqItem,
			"plan":    plan,
		})
		return

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleClarificationAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Answers map[string]string `json:"answers"`
		Skip    bool              `json:"skip"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.Lock()
	sess := s.pendingClarification
	if sess == nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no pending clarification session"})
		return
	}
	if s.running {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a pipeline execution is already running"})
		return
	}
	wsDir := s.workspaceDir
	artDir := s.artifactsDir
	provName := s.defaultProvider
	s.pendingClarification = nil
	s.mu.Unlock()

	if body.Answers == nil {
		body.Answers = map[string]string{}
	}
	md, _ := clarification.ResolveAnswers(filepath.Dir(artDir), sess, body.Answers)
	if md != "" {
		_ = os.MkdirAll(artDir, 0o755)
		_ = os.WriteFile(filepath.Join(artDir, "clarification-decisions.md"), []byte(md), 0o644)
	}
	if s.db != nil && sess.RequestID != "" {
		_ = s.db.UpdateRequestStatus(sess.RequestID, "running")
	}

	s.broadcast("clarification.answered", map[string]any{
		"request_id": sess.RequestID,
		"skipped":    body.Skip,
	})

	desc := sess.Description
	if md != "" {
		desc += "\n\n" + md
	}
	if _, err := s.startOrchestratorForRequest(r.Context(), runtime.OrchestrateRequest{
		ProjectName:     sess.ProjectName,
		ProjectRoot:     wsDir,
		RequestType:     "feature",
		Title:           sess.Title,
		Description:     desc,
		CreateGitBranch: true,
	}, provName); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":     "started",
		"request_id": sess.RequestID,
	})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	var list []storage.ExecutionRecord
	if s.db != nil {
		list, _ = s.db.ListExecutions("", 50)
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": list})
}

func (s *Server) loadProjectPermissions(projectID string) security.PermissionPolicy {
	pol := security.DefaultPermissionPolicy()
	if s.db == nil {
		return pol
	}
	key := "permissions:" + projectID
	if raw, ok := s.db.GetSetting(key); ok {
		_ = json.Unmarshal([]byte(raw), &pol)
	}
	return pol
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Provider    string                     `json:"provider"`
		AutoApprove *bool                      `json:"auto_approve"`
		Permissions *security.PermissionPolicy `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	activeProjID := s.activeProjectID
	if body.Provider != "" {
		s.defaultProvider = body.Provider
		if s.db != nil {
			_ = s.db.SetSetting("default_provider", body.Provider)
		}
	}
	if body.AutoApprove != nil {
		s.autoApprove = *body.AutoApprove
		if s.db != nil {
			val := "false"
			if *body.AutoApprove {
				val = "true"
			}
			_ = s.db.SetSetting("auto_approve", val)
		}
	}
	if body.Permissions != nil && s.db != nil {
		if raw, err := json.Marshal(body.Permissions); err == nil {
			_ = s.db.SetSetting("permissions:"+activeProjID, string(raw))
		}
	}
	defProv := s.defaultProvider
	autoApp := s.autoApprove
	s.mu.Unlock()

	perms := s.loadProjectPermissions(activeProjID)
	s.broadcast("config.updated", map[string]any{
		"provider":     defProv,
		"auto_approve": autoApp,
		"permissions":  perms,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"provider":     defProv,
		"auto_approve": autoApp,
		"permissions":  perms,
	})
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Decision        string `json:"decision"`
		ApprovedBy      string `json:"approved_by"`
		Comment         string `json:"comment"`
		Provider        string `json:"provider"`
		Model           string `json:"model"`
		AutoApproveNext bool   `json:"auto_approve"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Decision == "" {
		req.Decision = "approve"
	}

	prov, err := s.resolveProv(req.Provider, req.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	reportPath := filepath.Join(s.artifactsDir, "workflow-run.json")
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a pipeline execution is already running"})
		return
	}
	s.running = true
	if s.lastReport != nil {
		s.lastReport.Status = "Running"
		s.lastReport.PendingGate = nil
	}
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}()

		s.broadcast("gate.decision", map[string]any{
			"decision":    req.Decision,
			"approved_by": req.ApprovedBy,
			"comment":     req.Comment,
		})

		s.mu.Lock()
		stageName := ""
		if s.lastReport != nil && s.lastReport.PendingGate != nil {
			stageName = s.lastReport.PendingGate.StageName
		} else if s.lastReport != nil {
			stageName = s.lastReport.SuspendedStage
		}
		activeReqID := s.activeRequestID
		activeProjID := s.activeProjectID
		s.mu.Unlock()

		if s.db != nil && activeProjID != "" {
			_ = s.db.RecordApproval(storage.ApprovalRecord{
				ID:        fmt.Sprintf("APR-%d", time.Now().UnixNano()),
				ProjectID: activeProjID,
				RequestID: activeReqID,
				StageName: stageName,
				Decision:  req.Decision,
				Actor:     req.ApprovedBy,
				Comment:   req.Comment,
				Timestamp: time.Now().UTC(),
			})
		}

		rep, runErr := runtime.ResumeWDL(context.Background(), runtime.ResumeOptions{
			ReportPath:      reportPath,
			Decision:        req.Decision,
			ApprovedBy:      req.ApprovedBy,
			Comment:         req.Comment,
			Provider:        prov,
			AutoApproveNext: req.AutoApproveNext,
			EventSink:       s.broadcast,
		})
		if rep != nil {
			s.mu.Lock()
			s.lastReport = rep
			s.mu.Unlock()
			s.recordRunOutcome(activeReqID, rep.FDLPath, prov.ProviderName(), rep.StartedAt, rep, runErr)
		}
		if runErr != nil {
			s.broadcast("workflow.failed", map[string]any{"error": runErr.Error()})
		}
		s.broadcast("status.refresh", map[string]any{"action": "approve"})
	}()

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "resuming"})
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		FDLPath  string `json:"fdl_path"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Apply    bool   `json:"apply"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if req.FDLPath == "" {
		if ws, err := host.LoadWorkspace(s.workspaceDir); err == nil && len(ws.FDLFiles) > 0 {
			req.FDLPath = ws.FDLFiles[0]
		}
	}
	if req.FDLPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no .fdl file available in workspace"})
		return
	}

	prov, err := s.resolveProv(req.Provider, req.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	res, err := runtime.RunGenerate(r.Context(), runtime.CodeGenOptions{
		FDLPath:  req.FDLPath,
		OutDir:   s.artifactsDir,
		Provider: prov,
		Apply:    req.Apply,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	s.mu.Lock()
	s.lastCodeGen = res
	s.mu.Unlock()

	s.broadcast("codegen.completed", map[string]any{
		"files":   len(res.Changes),
		"applied": res.Applied,
		"target":  res.TargetDir,
	})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleArtifact(w http.ResponseWriter, r *http.Request) {
	rawName := strings.TrimSpace(r.URL.Query().Get("name"))
	cleaned := filepath.Clean(filepath.FromSlash(rawName))
	if rawName == "" || cleaned == "." || strings.Contains(cleaned, "..") || filepath.IsAbs(cleaned) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid artifact name"})
		return
	}

	s.mu.RLock()
	artDir := s.artifactsDir
	wsDir := s.workspaceDir
	s.mu.RUnlock()

	// Check _fenix/artifacts first, then project workspace (e.g. docs/product-requirements.md).
	candidates := []string{
		filepath.Join(artDir, cleaned),
		filepath.Join(wsDir, cleaned),
	}
	for _, fullPath := range candidates {
		if data, err := os.ReadFile(fullPath); err == nil {
			writeJSON(w, http.StatusOK, map[string]string{
				"name":    filepath.ToSlash(cleaned),
				"content": string(data),
			})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "artifact not found"})
}

func (s *Server) listArtifacts() []string {
	s.mu.RLock()
	artDir := s.artifactsDir
	wsDir := s.workspaceDir
	plan := s.activePlan
	s.mu.RUnlock()

	seen := make(map[string]bool)
	var names []string
	add := func(n string) {
		n = filepath.ToSlash(strings.TrimSpace(n))
		if n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}

	if entries, err := os.ReadDir(artDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				add(e.Name())
			}
		}
	}
	if entries, err := os.ReadDir(filepath.Join(wsDir, "docs")); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				add("docs/" + e.Name())
			}
		}
	}
	if plan != nil {
		for _, st := range plan.Steps {
			if st.LoopResult != nil {
				for _, f := range st.LoopResult.FilesTouched {
					add(f)
				}
			}
		}
	}
	return names
}

func hasFenixSpecs(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "product.fdl")); err == nil {
		return true
	}
	ws, err := host.LoadWorkspace(dir)
	return err == nil && ws != nil && (len(ws.FDLFiles) > 0 || len(ws.WDLFiles) > 0)
}

func (s *Server) ensureCompilerHost(wsDir string) (*host.CompilerHost, error) {
	ch, err := host.NewCompilerHost(wsDir)
	if err == nil {
		return ch, nil
	}
	// Auto-initialize minimal product.fdl + workflow.wdl if the registered folder has none yet.
	name := filepath.Base(wsDir)
	desc := name + " software project"
	if s.db != nil {
		if p, pErr := s.db.FindProjectByPath(wsDir); pErr == nil && p != nil {
			if p.Name != "" {
				name = p.Name
			}
			if p.Description != "" {
				desc = p.Description
			}
		}
	}
	if _, wErr := wizard.CreateProject(context.Background(), wizard.NewProjectOptions{
		Name: name,
		Dir:  wsDir,
		Idea: desc,
	}); wErr != nil {
		return nil, fmt.Errorf("workspace %s has no Fénix specs and auto-init failed: %w", wsDir, wErr)
	}
	return host.NewCompilerHost(wsDir)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
