package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
)

// TriggerBinding maps a WDL trigger event to the workflow and pipeline it launches.
type TriggerBinding struct {
	EventName    string
	WorkflowName string
	PipelineName string
	WDLPath      string
}

// Workspace models a loaded Fénix project directory (SPEC-401).
type Workspace struct {
	RootDir      string
	VersionToken string
	FDLFiles     []string
	WDLFiles     []string
	PMFFiles     []string
	Validation   *parser.WorkspaceValidationResult
	Triggers     map[string][]TriggerBinding
}

// LoadWorkspace discovers all .fdl, .wdl, and .pmf documents under rootDir,
// validates them (including cross-file WDL↔PMF contracts), computes a deterministic
// VersionToken, and indexes all WDL event triggers.
func LoadWorkspace(rootDir string) (*Workspace, error) {
	info, err := os.Stat(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed to access workspace %s: %w", rootDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace path %s is not a directory", rootDir)
	}

	ws := &Workspace{
		RootDir:  rootDir,
		Triggers: make(map[string][]TriggerBinding),
	}

	var allFiles []string
	err = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "_fenix" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".fdl":
			ws.FDLFiles = append(ws.FDLFiles, path)
			allFiles = append(allFiles, path)
		case ".wdl":
			ws.WDLFiles = append(ws.WDLFiles, path)
			allFiles = append(allFiles, path)
		case ".pmf":
			ws.PMFFiles = append(ws.PMFFiles, path)
			allFiles = append(allFiles, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(allFiles)
	sort.Strings(ws.FDLFiles)
	sort.Strings(ws.WDLFiles)
	sort.Strings(ws.PMFFiles)

	if len(allFiles) == 0 {
		return nil, fmt.Errorf("no .fdl, .wdl, or .pmf files found in %s", rootDir)
	}

	// Compute deterministic Workspace VersionToken (SHA-256 over relative path + content).
	h := sha256.New()
	for _, f := range allFiles {
		rel, _ := filepath.Rel(rootDir, f)
		raw, readErr := os.ReadFile(f)
		if readErr != nil {
			return nil, readErr
		}
		h.Write([]byte(filepath.ToSlash(rel)))
		h.Write([]byte{0})
		h.Write(raw)
		h.Write([]byte{0})
	}
	ws.VersionToken = "ws_" + hex.EncodeToString(h.Sum(nil))[:16]

	valRes, err := parser.ValidateWorkspace(allFiles)
	if err != nil {
		return nil, err
	}
	ws.Validation = valRes

	// Index all WDL triggers across the workspace.
	for _, fileRes := range valRes.Files {
		wdlDoc, ok := fileRes.Node.(*grammar.WorkflowDocumentNode)
		if !ok {
			continue
		}
		for _, trig := range wdlDoc.Triggers {
			ws.Triggers[trig.EventName] = append(ws.Triggers[trig.EventName], TriggerBinding{
				EventName:    trig.EventName,
				WorkflowName: wdlDoc.WorkflowName,
				PipelineName: trig.PipelineName,
				WDLPath:      fileRes.FilePath,
			})
		}
	}

	return ws, nil
}

// EventNames returns all registered WDL trigger event names in sorted order.
func (w *Workspace) EventNames() []string {
	names := make([]string, 0, len(w.Triggers))
	for k := range w.Triggers {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// EmitOptions configures executing pipelines triggered by an EventBus event.
type EmitOptions struct {
	FDLPath     string // Optional override; defaults to first workspace FDL file
	OutDir      string
	Provider    contracts.AIProvider
	GateHandler runtime.GateHandler
	EventSink   runtime.StageEventSink
}

// CompilerHost orchestrates a Workspace and EventBus, dispatching WDL pipelines
// automatically when matching domain events are emitted (SPEC-400).
type CompilerHost struct {
	Workspace *Workspace
	EventBus  *EventBus

	mu      sync.Mutex
	reports []*runtime.WorkflowRunReport
}

// NewCompilerHost loads a Workspace and attaches a fresh EventBus.
func NewCompilerHost(rootDir string) (*CompilerHost, error) {
	ws, err := LoadWorkspace(rootDir)
	if err != nil {
		return nil, err
	}
	return &CompilerHost{
		Workspace: ws,
		EventBus:  NewEventBus(),
	}, nil
}

// Emit publishes an event on the EventBus and runs every WDL pipeline registered for that event.
func (h *CompilerHost) Emit(ctx context.Context, eventName string, opts EmitOptions) ([]*runtime.WorkflowRunReport, error) {
	if h.Workspace.Validation != nil && h.Workspace.Validation.HasErrors() {
		return nil, fmt.Errorf("workspace %s has validation errors; fix them before emitting events", h.Workspace.RootDir)
	}

	bindings := h.Workspace.Triggers[eventName]
	if len(bindings) == 0 {
		return nil, fmt.Errorf("no WDL triggers registered for event %q (available: %v)", eventName, h.Workspace.EventNames())
	}

	fdlPath := opts.FDLPath
	if fdlPath == "" && len(h.Workspace.FDLFiles) > 0 {
		fdlPath = h.Workspace.FDLFiles[0]
	}

	var runReports []*runtime.WorkflowRunReport
	var runMu sync.Mutex

	// Register temporary subscribers for this event dispatch on the EventBus.
	var unsubs []func()
	for _, binding := range bindings {
		b := binding
		unsub := h.EventBus.Subscribe(eventName, func(execCtx context.Context, evt Event) error {
			rep, runErr := runtime.RunWDL(execCtx, runtime.WDLRunOptions{
				WDLPath:      b.WDLPath,
				FDLPath:      fdlPath,
				PipelineName: b.PipelineName,
				OutDir:       opts.OutDir,
				Provider:     opts.Provider,
				GateHandler:  opts.GateHandler,
				EventSink:    opts.EventSink,
			})
			if rep != nil {
				runMu.Lock()
				runReports = append(runReports, rep)
				runMu.Unlock()
			}
			return runErr
		})
		unsubs = append(unsubs, unsub)
	}
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	errs := h.EventBus.Publish(ctx, Event{
		Topic:  eventName,
		Source: "fenix.compiler_host",
		Payload: map[string]any{
			"workspace_version": h.Workspace.VersionToken,
			"fdl_path":          fdlPath,
		},
	})

	h.mu.Lock()
	h.reports = append(h.reports, runReports...)
	h.mu.Unlock()

	if len(errs) > 0 {
		return runReports, errs[0]
	}
	return runReports, nil
}
