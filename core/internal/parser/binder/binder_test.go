package binder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
)

func parseDoc(t *testing.T, g grammar.Grammar, src, name string) DocumentEntry {
	t.Helper()
	p := parser.NewParser(g, src, name)
	node, err := p.Parse()
	if err != nil {
		t.Fatalf("parse %s failed: %v", name, err)
	}
	return DocumentEntry{File: name, Node: node}
}

func TestBinder_ValidWDLAndPMFContracts(t *testing.T) {
	discPMF := parseDoc(t, grammar.NewPMFGrammar(), `
processor DiscoveryProcessor
version 1.0
contracts
    consumes
        - EngineeringIR
    produces
        - ProductIR
`, "discovery.pmf")

	reqPMF := parseDoc(t, grammar.NewPMFGrammar(), `
processor RequirementsProcessor
version 1.0
contracts
    consumes
        - ProductIR
    produces
        - RequirementsIR
`, "requirements.pmf")

	archPMF := parseDoc(t, grammar.NewPMFGrammar(), `
processor ArchitectureProcessor
version 1.0
contracts
    consumes
        - RequirementsIR
    produces
        - ArchitectureIR
`, "architecture.pmf")

	wdl := parseDoc(t, grammar.NewWDLGrammar(), `
workflow ValidFlow

on ProductUpdated
    pipeline Main

pipeline Main

stage Discovery
    processor DiscoveryProcessor

stage Requirements
    depends Discovery
    processor RequirementsProcessor

stage Architecture
    depends Requirements
    processor ArchitectureProcessor
`, "valid.wdl")

	res := Bind([]DocumentEntry{discPMF, reqPMF, archPMF, wdl})
	if res.HasErrors() {
		t.Fatalf("expected 0 binding errors, got %v", res.Diagnostics)
	}
	if len(res.Bindings) < 6 {
		t.Errorf("expected at least 6 resolved bindings (trigger, depends, pmf), got %d", len(res.Bindings))
	}
}

func TestBinder_DetectsStaticContractMismatch(t *testing.T) {
	discPMF := parseDoc(t, grammar.NewPMFGrammar(), `
processor DiscoveryProcessor
version 1.0
contracts
    consumes
        - EngineeringIR
    produces
        - ProductIR
`, "discovery.pmf")

	devPMF := parseDoc(t, grammar.NewPMFGrammar(), `
processor DevelopmentProcessor
version 1.0
contracts
    consumes
        - ArchitectureIR
    produces
        - DevelopmentIR
`, "development.pmf")

	// Broken pipeline: Development depends directly on Discovery (missing ArchitectureIR!)
	wdl := parseDoc(t, grammar.NewWDLGrammar(), `
workflow BrokenContracts

pipeline Main

stage Discovery
    processor DiscoveryProcessor

stage Development
    depends Discovery
    processor DevelopmentProcessor
`, "broken.wdl")

	res := Bind([]DocumentEntry{discPMF, devPMF, wdl})
	if !res.HasErrors() {
		t.Fatal("expected static contract mismatch error, got none")
	}

	found := false
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, "ArchitectureIR") && strings.Contains(d.Message, "DevelopmentProcessor") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected ArchitectureIR contract mismatch diagnostic, got %v", res.Diagnostics)
	}
}

func TestBinder_DetectsDuplicatePMFManifest(t *testing.T) {
	p1 := parseDoc(t, grammar.NewPMFGrammar(), "processor DupProc\nversion 1.0\n", "a.pmf")
	p2 := parseDoc(t, grammar.NewPMFGrammar(), "processor DupProc\nversion 2.0\n", "b.pmf")

	res := Bind([]DocumentEntry{p1, p2})
	if !res.HasErrors() {
		t.Fatal("expected duplicate processor manifest error")
	}
}

func TestBinder_AllFenixExamplesClean(t *testing.T) {
	examplesDir := filepath.Join("..", "..", "..", "..", "fenix-examples")
	var docs []DocumentEntry

	err := filepath.WalkDir(examplesDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".fdl":
			docs = append(docs, parseDoc(t, grammar.NewFDLGrammar(), string(raw), path))
		case ".wdl":
			docs = append(docs, parseDoc(t, grammar.NewWDLGrammar(), string(raw), path))
		case ".pmf":
			docs = append(docs, parseDoc(t, grammar.NewPMFGrammar(), string(raw), path))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk fenix-examples failed: %v", err)
	}

	res := Bind(docs)
	if res.HasErrors() {
		t.Fatalf("expected fenix-examples cross-file binding to pass, got %v", res.Diagnostics)
	}
	if len(res.Symbols.All()) == 0 || len(res.Bindings) == 0 {
		t.Errorf("expected symbols and bindings, got symbols=%d bindings=%d", len(res.Symbols.All()), len(res.Bindings))
	}
}
