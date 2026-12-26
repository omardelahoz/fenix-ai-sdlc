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
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/config"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/host"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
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

	mu          sync.RWMutex
	lastReport  *runtime.WorkflowRunReport
	lastCodeGen *runtime.CodeGenResult
	running     bool
	activeStage string
	activeProc  string
	feed        []LiveEvent
	sseClients  map[chan LiveEvent]struct{}
}

// NewServer constructs a Mission Control UI server for workspaceDir.
func NewServer(workspaceDir, agentsDir, artifactsDir string, resolver ProviderResolver) *Server {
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

	s := &Server{
		workspaceDir: workspaceDir,
		agentsDir:    agentsDir,
		artifactsDir: artifactsDir,
		resolveProv:  resolver,
		sseClients:   make(map[chan LiveEvent]struct{}),
	}
	s.loadExistingReport()
	return s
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
		}
	case "processor.started":
		if p, ok := payload["processor"].(string); ok {
			s.activeProc = p
		}
	case "processor.completed", "processor.failed":
		s.activeProc = ""
	case "workflow.completed", "gate.suspended", "stage.failed":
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
	ws, wsErr := host.LoadWorkspace(s.workspaceDir)
	agentList, _ := agents.LoadAllAgents(s.agentsDir)
	activeProv, activeModel, provSource := config.ResolveProviderName("", "")

	s.mu.RLock()
	rep := s.lastReport
	codeGen := s.lastCodeGen
	running := s.running
	activeStage := s.activeStage
	activeProc := s.activeProc
	feedCopy := append([]LiveEvent(nil), s.feed...)
	s.mu.RUnlock()

	wsSummary := map[string]any{"dir": s.workspaceDir}
	if wsErr == nil && ws != nil {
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

	writeJSON(w, http.StatusOK, map[string]any{
		"workspace":       wsSummary,
		"providers":       config.DetectProviders(),
		"active_provider": activeProv,
		"active_model":    activeModel,
		"provider_source": provSource,
		"agents":          agentList,
		"running":         running,
		"active_stage":    activeStage,
		"active_proc":     activeProc,
		"last_report":     rep,
		"last_codegen":    codeGen,
		"feed":            feedCopy,
		"artifacts":       s.listArtifacts(),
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

	for {
		select {
		case <-r.Context().Done():
			return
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
		Event       string `json:"event"`
		FDLPath     string `json:"fdl_path"`
		Provider    string `json:"provider"`
		Model       string `json:"model"`
		AutoApprove bool   `json:"auto_approve"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if req.Event == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "event is required"})
		return
	}

	prov, err := s.resolveProv(req.Provider, req.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	ch, err := host.NewCompilerHost(s.workspaceDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	gateHandler := runtime.SuspendOnGateHandler
	if req.AutoApprove {
		gateHandler = runtime.AutoApproveGateHandler
	}

	s.mu.Lock()
	s.running = true
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}()

		s.broadcast("workflow.started", map[string]any{
			"event":    req.Event,
			"provider": prov.ProviderName(),
		})

		reports, runErr := ch.Emit(context.Background(), req.Event, host.EmitOptions{
			FDLPath:     req.FDLPath,
			OutDir:      s.artifactsDir,
			Provider:    prov,
			GateHandler: gateHandler,
			EventSink:   s.broadcast,
		})
		if len(reports) > 0 {
			s.mu.Lock()
			s.lastReport = reports[len(reports)-1]
			s.mu.Unlock()
		}
		if runErr != nil {
			s.broadcast("workflow.failed", map[string]any{"error": runErr.Error()})
		}
		s.broadcast("status.refresh", map[string]any{"event": req.Event})
	}()

	writeJSON(w, http.StatusAccepted, map[string]string{
		"status":   "started",
		"event":    req.Event,
		"provider": prov.ProviderName(),
	})
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ApprovedBy      string `json:"approved_by"`
		Comment         string `json:"comment"`
		Provider        string `json:"provider"`
		Model           string `json:"model"`
		AutoApproveNext bool   `json:"auto_approve"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	prov, err := s.resolveProv(req.Provider, req.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	reportPath := filepath.Join(s.artifactsDir, "workflow-run.json")
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}()

		s.broadcast("gate.approved", map[string]any{
			"approved_by": req.ApprovedBy,
			"comment":     req.Comment,
		})

		rep, runErr := runtime.ResumeWDL(context.Background(), runtime.ResumeOptions{
			ReportPath:      reportPath,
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
	name := filepath.Base(r.URL.Query().Get("name"))
	if name == "" || name == "." || strings.Contains(name, "..") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid artifact name"})
		return
	}

	data, err := os.ReadFile(filepath.Join(s.artifactsDir, name))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "artifact not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"name":    name,
		"content": string(data),
	})
}

func (s *Server) listArtifacts() []string {
	entries, err := os.ReadDir(s.artifactsDir)
	if err != nil {
		return []string{}
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
