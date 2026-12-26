package codegen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
)

func TestParseCodeBundle_FencedAndRawJSON(t *testing.T) {
	fenced := "Here is your generated code:\n```json\n{\"product_name\":\"Demo\",\"summary\":\"ok\",\"files\":[{\"path\":\"main.go\",\"content\":\"package main\\n\"}]}\n```\nDone."
	bundle, err := ParseCodeBundle(fenced)
	if err != nil {
		t.Fatalf("ParseCodeBundle failed: %v", err)
	}
	if bundle.ProductName != "Demo" || len(bundle.Files) != 1 || bundle.Files[0].Path != "main.go" {
		t.Errorf("unexpected parsed bundle: %+v", bundle)
	}
}

func TestValidateRelativePath_BlocksTraversalAndUnsafePaths(t *testing.T) {
	target := t.TempDir()
	unsafe := []string{
		"../outside.go",
		"sub/../../outside.go",
		"/etc/passwd",
		`C:\Windows\system32\evil.dll`,
		".git/config",
		"",
	}
	for _, p := range unsafe {
		if _, err := ValidateRelativePath(target, p); err == nil {
			t.Errorf("expected ValidateRelativePath(%q) to fail", p)
		}
	}

	if _, err := ValidateRelativePath(target, "internal/service/todo.go"); err != nil {
		t.Errorf("expected valid relative path to succeed, got: %v", err)
	}
}

func TestBuildDeterministicGoScaffold_PlanAndApply(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	raw, err := os.ReadFile(fdlPath)
	if err != nil {
		t.Fatalf("read todo-app.fdl: %v", err)
	}

	node, err := parser.NewParser(grammar.NewFDLGrammar(), string(raw), fdlPath).Parse()
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	engIR, err := ir.BuildEngineeringIR(node.(*grammar.DocumentNode))
	if err != nil {
		t.Fatalf("BuildEngineeringIR failed: %v", err)
	}

	bundle := BuildDeterministicGoScaffold(engIR)
	if len(bundle.Files) < 10 {
		t.Fatalf("expected >= 10 generated files for TodoApp, got %d", len(bundle.Files))
	}

	target := t.TempDir()
	plan, err := WritePlan(target, bundle)
	if err != nil {
		t.Fatalf("WritePlan failed: %v", err)
	}
	for _, ch := range plan {
		if ch.Action != ActionCreate {
			t.Errorf("expected CREATE in initial plan for %s, got %s", ch.Path, ch.Action)
		}
	}

	if _, err := ApplyBundle(target, bundle); err != nil {
		t.Fatalf("ApplyBundle failed: %v", err)
	}

	// Second WritePlan should report all UNCHANGED
	plan2, err := WritePlan(target, bundle)
	if err != nil {
		t.Fatalf("second WritePlan failed: %v", err)
	}
	for _, ch := range plan2 {
		if ch.Action != ActionUnchanged {
			t.Errorf("expected UNCHANGED after apply for %s, got %s", ch.Path, ch.Action)
		}
	}
}
