package binder

import (
	"fmt"
	"sort"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/lexer"
)

// SymbolKind classifies declarations in the Fénix SymbolTable (SPEC-306).
type SymbolKind string

const (
	SymbolProduct           SymbolKind = "Product"
	SymbolFeature           SymbolKind = "Feature"
	SymbolStory             SymbolKind = "Story"
	SymbolWorkflow          SymbolKind = "Workflow"
	SymbolPipeline          SymbolKind = "Pipeline"
	SymbolStage             SymbolKind = "Stage"
	SymbolProcessorManifest SymbolKind = "ProcessorManifest"
)

// Symbol represents a named declaration across FDL, WDL, and PMF documents.
type Symbol struct {
	ID   string
	Name string
	Kind SymbolKind
	File string
	Span lexer.Span
	Node grammar.Node
}

// Binding represents a resolved reference between two symbols (SPEC-307).
type Binding struct {
	FromSymbolID string
	ToSymbolID   string
	Kind         string // e.g. "StageToProcessorManifest", "TriggerToPipeline", "StageDependsOn"
	File         string
	Span         lexer.Span
}

// Diagnostic represents a cross-file binding or contract validation issue.
type Diagnostic struct {
	Severity string // "error" or "warning"
	File     string
	Span     lexer.Span
	Message  string
}

func (d Diagnostic) String() string {
	loc := d.File
	if d.Span.Start.Line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", d.File, d.Span.Start.Line, d.Span.Start.Column)
	}
	if loc != "" {
		return fmt.Sprintf("[%s] %s: %s", d.Severity, loc, d.Message)
	}
	return fmt.Sprintf("[%s] %s", d.Severity, d.Message)
}

// SymbolTable stores symbols indexed by kind and name.
type SymbolTable struct {
	byKind map[SymbolKind]map[string]*Symbol
	all    []*Symbol
}

// NewSymbolTable creates an empty SymbolTable.
func NewSymbolTable() *SymbolTable {
	return &SymbolTable{
		byKind: make(map[SymbolKind]map[string]*Symbol),
	}
}

// Define inserts a symbol and returns the existing symbol if a duplicate is found.
func (t *SymbolTable) Define(sym *Symbol) (*Symbol, bool) {
	if _, ok := t.byKind[sym.Kind]; !ok {
		t.byKind[sym.Kind] = make(map[string]*Symbol)
	}
	if existing, exists := t.byKind[sym.Kind][sym.Name]; exists {
		return existing, false
	}
	t.byKind[sym.Kind][sym.Name] = sym
	t.all = append(t.all, sym)
	return nil, true
}

// Lookup finds a symbol by kind and name.
func (t *SymbolTable) Lookup(kind SymbolKind, name string) (*Symbol, bool) {
	if m, ok := t.byKind[kind]; ok {
		sym, exists := m[name]
		return sym, exists
	}
	return nil, false
}

// All returns all declared symbols.
func (t *SymbolTable) All() []*Symbol {
	return t.all
}

// DocumentEntry pairs a parsed AST root with its source file path.
type DocumentEntry struct {
	File string
	Node grammar.Node
}

// BindResult contains the resolved SymbolTable, cross-file Bindings, and Diagnostics.
type BindResult struct {
	Symbols     *SymbolTable
	Bindings    []Binding
	Diagnostics []Diagnostic
}

// HasErrors returns true if any diagnostic has severity "error".
func (r *BindResult) HasErrors() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == "error" {
			return true
		}
	}
	return false
}

// Bind builds a cross-file SymbolTable, resolves WDL↔PMF bindings, and performs
// static contract validation (consumes/produces along the WDL DAG) per SPEC-105 & SPEC-307.
func Bind(docs []DocumentEntry) *BindResult {
	res := &BindResult{
		Symbols: NewSymbolTable(),
	}

	// Pass 1: Declare all symbols across all files.
	for _, entry := range docs {
		switch doc := entry.Node.(type) {
		case *grammar.DocumentNode:
			defineOrReport(res, &Symbol{
				ID:   "product:" + doc.ProductName,
				Name: doc.ProductName,
				Kind: SymbolProduct,
				File: entry.File,
				Span: doc.Span(),
				Node: doc,
			})
			for _, f := range doc.Features {
				res.Symbols.Define(&Symbol{
					ID:   fmt.Sprintf("feature:%s.%s", doc.ProductName, f.Name),
					Name: doc.ProductName + "." + f.Name,
					Kind: SymbolFeature,
					File: entry.File,
					Span: f.Span(),
					Node: f,
				})
				for _, s := range f.Stories {
					res.Symbols.Define(&Symbol{
						ID:   fmt.Sprintf("story:%s.%s.%s", doc.ProductName, f.Name, s.Name),
						Name: doc.ProductName + "." + f.Name + "." + s.Name,
						Kind: SymbolStory,
						File: entry.File,
						Span: s.Span(),
						Node: s,
					})
				}
			}

		case *grammar.ProcessorManifestNode:
			defineOrReport(res, &Symbol{
				ID:   "pmf:" + doc.Name,
				Name: doc.Name,
				Kind: SymbolProcessorManifest,
				File: entry.File,
				Span: doc.Span(),
				Node: doc,
			})

		case *grammar.WorkflowDocumentNode:
			defineOrReport(res, &Symbol{
				ID:   "workflow:" + doc.WorkflowName,
				Name: doc.WorkflowName,
				Kind: SymbolWorkflow,
				File: entry.File,
				Span: doc.Span(),
				Node: doc,
			})
			for _, p := range doc.Pipelines {
				res.Symbols.Define(&Symbol{
					ID:   fmt.Sprintf("pipeline:%s.%s", doc.WorkflowName, p.Name),
					Name: doc.WorkflowName + "." + p.Name,
					Kind: SymbolPipeline,
					File: entry.File,
					Span: p.Span(),
					Node: p,
				})
				for _, st := range p.Stages {
					res.Symbols.Define(&Symbol{
						ID:   fmt.Sprintf("stage:%s.%s.%s", doc.WorkflowName, p.Name, st.Name),
						Name: doc.WorkflowName + "." + p.Name + "." + st.Name,
						Kind: SymbolStage,
						File: entry.File,
						Span: st.Span(),
						Node: st,
					})
				}
			}
		}
	}

	// Pass 2: Resolve WDL references and validate PMF contracts along every pipeline DAG.
	for _, entry := range docs {
		wdlDoc, ok := entry.Node.(*grammar.WorkflowDocumentNode)
		if !ok {
			continue
		}

		// Bind triggers -> pipelines
		for _, trig := range wdlDoc.Triggers {
			if pSym, exists := res.Symbols.Lookup(SymbolPipeline, wdlDoc.WorkflowName+"."+trig.PipelineName); exists {
				res.Bindings = append(res.Bindings, Binding{
					FromSymbolID: "trigger:" + wdlDoc.WorkflowName + "." + trig.EventName,
					ToSymbolID:   pSym.ID,
					Kind:         "TriggerToPipeline",
					File:         entry.File,
					Span:         trig.Span(),
				})
			}
		}

		for _, pipe := range wdlDoc.Pipelines {
			validatePipelineContracts(res, entry.File, wdlDoc.WorkflowName, pipe)
		}
	}

	return res
}

func validatePipelineContracts(res *BindResult, file, workflowName string, pipe *grammar.PipelineNode) {
	stagesByName := make(map[string]*grammar.StageNode, len(pipe.Stages))
	for _, st := range pipe.Stages {
		stagesByName[st.Name] = st
	}

	// Collect all IR types produced by each stage (from resolved PMF manifests).
	producedByStage := make(map[string]map[string]bool, len(pipe.Stages))
	stageManifests := make(map[string][]*grammar.ProcessorManifestNode, len(pipe.Stages))

	for _, st := range pipe.Stages {
		stageID := fmt.Sprintf("stage:%s.%s.%s", workflowName, pipe.Name, st.Name)
		producedByStage[st.Name] = make(map[string]bool)

		for _, dep := range st.Dependencies {
			if depSym, exists := res.Symbols.Lookup(SymbolStage, workflowName+"."+pipe.Name+"."+dep); exists {
				res.Bindings = append(res.Bindings, Binding{
					FromSymbolID: stageID,
					ToSymbolID:   depSym.ID,
					Kind:         "StageDependsOn",
					File:         file,
					Span:         st.Span(),
				})
			}
		}

		for _, proc := range stageProcessors(st) {
			if pmfSym, exists := res.Symbols.Lookup(SymbolProcessorManifest, proc.Name); exists {
				res.Bindings = append(res.Bindings, Binding{
					FromSymbolID: stageID,
					ToSymbolID:   pmfSym.ID,
					Kind:         "StageToProcessorManifest",
					File:         file,
					Span:         proc.Span(),
				})
				if pmfNode, ok := pmfSym.Node.(*grammar.ProcessorManifestNode); ok {
					stageManifests[st.Name] = append(stageManifests[st.Name], pmfNode)
					if pmfNode.Contracts != nil {
						for _, prod := range pmfNode.Contracts.Produces {
							producedByStage[st.Name][prod] = true
						}
					}
				}
			}
		}
	}

	// Compute transitive available IRs for any stage (EngineeringIR is always available from FDL).
	var collectUpstreamIRs func(stageName string, visited map[string]bool, out map[string]bool)
	collectUpstreamIRs = func(stageName string, visited map[string]bool, out map[string]bool) {
		st := stagesByName[stageName]
		if st == nil {
			return
		}
		for _, dep := range st.Dependencies {
			if visited[dep] {
				continue
			}
			visited[dep] = true
			for irType := range producedByStage[dep] {
				out[irType] = true
			}
			collectUpstreamIRs(dep, visited, out)
		}
	}

	// Validate consumes contracts for every resolved processor manifest in the pipeline.
	for _, st := range pipe.Stages {
		manifests := stageManifests[st.Name]
		if len(manifests) == 0 {
			continue
		}

		available := map[string]bool{
			"EngineeringIR": true,
		}
		collectUpstreamIRs(st.Name, make(map[string]bool), available)

		for _, pmf := range manifests {
			if pmf.Contracts == nil {
				continue
			}
			for _, reqIR := range pmf.Contracts.Consumes {
				if !available[reqIR] {
					availList := sortedKeys(available)
					res.Diagnostics = append(res.Diagnostics, Diagnostic{
						Severity: "error",
						File:     file,
						Span:     st.Span(),
						Message: fmt.Sprintf(
							"contract mismatch in pipeline %q stage %q: processor %q consumes %q, but upstream stages only provide %v",
							pipe.Name, st.Name, pmf.Name, reqIR, availList,
						),
					})
				}
			}
		}
	}
}

func stageProcessors(st *grammar.StageNode) []*grammar.ProcessorNode {
	var procs []*grammar.ProcessorNode
	if st.Processor != nil {
		procs = append(procs, st.Processor)
	}
	if st.Fanout != nil {
		procs = append(procs, st.Fanout.Processors...)
	}
	return procs
}

func defineOrReport(res *BindResult, sym *Symbol) {
	if existing, ok := res.Symbols.Define(sym); !ok {
		res.Diagnostics = append(res.Diagnostics, Diagnostic{
			Severity: "error",
			File:     sym.File,
			Span:     sym.Span,
			Message:  fmt.Sprintf("duplicate %s %q (already declared in %s)", sym.Kind, sym.Name, existing.File),
		})
	}
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
