package ir

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
)

func TestBuildEngineeringIR_TodoAppDeterministicHash(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	raw, err := os.ReadFile(fdlPath)
	if err != nil {
		t.Fatalf("failed to read %s: %v", fdlPath, err)
	}

	p1 := parser.NewParser(grammar.NewFDLGrammar(), string(raw), fdlPath)
	n1, err := p1.Parse()
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	art1, ir1, err := BuildEngineeringIRArtifact(n1.(*grammar.DocumentNode))
	if err != nil {
		t.Fatalf("BuildEngineeringIRArtifact failed: %v", err)
	}

	// Build a second time to verify deterministic hashing
	p2 := parser.NewParser(grammar.NewFDLGrammar(), string(raw), fdlPath)
	n2, err := p2.Parse()
	if err != nil {
		t.Fatalf("second parse failed: %v", err)
	}
	art2, _, err := BuildEngineeringIRArtifact(n2.(*grammar.DocumentNode))
	if err != nil {
		t.Fatalf("second BuildEngineeringIRArtifact failed: %v", err)
	}

	if art1.Metadata.Hash != art2.Metadata.Hash {
		t.Errorf("expected deterministic hash, got %s vs %s", art1.Metadata.Hash, art2.Metadata.Hash)
	}
	if art1.ID != art2.ID {
		t.Errorf("expected deterministic artifact ID, got %s vs %s", art1.ID, art2.ID)
	}
	if ir1.Product.Name != "TodoApp" {
		t.Errorf("Product.Name = %q, want TodoApp", ir1.Product.Name)
	}
	if len(ir1.Features) != 4 {
		t.Errorf("len(Features) = %d, want 4", len(ir1.Features))
	}
	if len(ir1.Dependencies) == 0 {
		t.Error("expected non-empty dependency edges")
	}

	// Mutating a requirement must change the hash (cache invalidation)
	doc2 := n2.(*grammar.DocumentNode)
	doc2.Features[0].Stories[0].Requirements[0] = "Changed requirement"
	art3, _, err := BuildEngineeringIRArtifact(doc2)
	if err != nil {
		t.Fatalf("third BuildEngineeringIRArtifact failed: %v", err)
	}
	if art3.Metadata.Hash == art1.Metadata.Hash {
		t.Error("expected hash to change when requirement is modified")
	}
}
