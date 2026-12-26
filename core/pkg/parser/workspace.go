package parser

import (
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/binder"
)

// BindingDiagnostic represents a cross-file symbol or WDL↔PMF contract diagnostic.
type BindingDiagnostic = binder.Diagnostic

// WorkspaceValidationResult combines per-file validation with cross-file Binding & PMF contract checks.
type WorkspaceValidationResult struct {
	Files              []*ValidationResult
	SymbolCount        int
	BindingCount       int
	BindingDiagnostics []BindingDiagnostic
}

// HasErrors returns true if any file or cross-file binding check has errors.
func (w *WorkspaceValidationResult) HasErrors() bool {
	for _, f := range w.Files {
		if f.HasErrors() {
			return true
		}
	}
	for _, d := range w.BindingDiagnostics {
		if d.Severity == "error" {
			return true
		}
	}
	return false
}

// ValidateWorkspace validates all given files individually and then runs cross-file
// SymbolTable binding and WDL↔PMF static contract analysis (SPEC-105 & SPEC-307).
func ValidateWorkspace(files []string) (*WorkspaceValidationResult, error) {
	ws := &WorkspaceValidationResult{
		Files: make([]*ValidationResult, 0, len(files)),
	}

	var docs []binder.DocumentEntry
	for _, file := range files {
		res, err := ValidateFile(file)
		if err != nil {
			return nil, err
		}
		ws.Files = append(ws.Files, res)
		if res.Node != nil {
			docs = append(docs, binder.DocumentEntry{
				File: file,
				Node: res.Node,
			})
		}
	}

	bindRes := binder.Bind(docs)
	ws.SymbolCount = len(bindRes.Symbols.All())
	ws.BindingCount = len(bindRes.Bindings)
	ws.BindingDiagnostics = bindRes.Diagnostics

	return ws, nil
}
