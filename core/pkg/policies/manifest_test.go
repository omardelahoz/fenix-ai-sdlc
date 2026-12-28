package policies

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateBundle_FenixSystemRealBundle(t *testing.T) {
	root := filepath.Join("..", "..", "..", "fenix-system")
	resolver, report, err := NewPolicyResolver(root)
	if err != nil {
		t.Fatalf("NewPolicyResolver failed on fenix-system: %v", err)
	}

	if report.PolicyCount != 18 {
		t.Errorf("expected 18 policies, got %d", report.PolicyCount)
	}
	if report.ControlCount != 116 {
		t.Errorf("expected 116 unique controls, got %d", report.ControlCount)
	}
	if report.AgentCount != 9 {
		t.Errorf("expected 9 bound agents, got %d", report.AgentCount)
	}

	// Pilot: backend-developer must resolve exactly 13 policies in manifest order with zero duplication.
	res, err := resolver.ResolveForAgent("backend-developer")
	if err != nil {
		t.Fatalf("ResolveForAgent(backend-developer) failed: %v", err)
	}
	if len(res.Policies) != 13 {
		t.Fatalf("expected 13 policies for backend-developer, got %d", len(res.Policies))
	}
	if res.AgentVersion != "1.2.0" {
		t.Errorf("expected agent version 1.2.0, got %s", res.AgentVersion)
	}
	if !strings.Contains(res.PromptSection, "Governed Shared Engineering Policies") {
		t.Errorf("expected governed header in PromptSection")
	}

	// Verify exact counts for all 9 agents per INTEGRATION.md
	expectedCounts := map[string]int{
		"backend-developer":  13,
		"code-reviewer":      17,
		"database-expert":    15,
		"devops-engineer":    14,
		"frontend-developer": 15,
		"product-analyst":    11,
		"qa-engineer":        17,
		"solution-architect": 16,
		"ui-ux-designer":     11,
	}
	for id, want := range expectedCounts {
		r, err := resolver.ResolveForAgent(id)
		if err != nil {
			t.Fatalf("ResolveForAgent(%s) failed: %v", id, err)
		}
		if len(r.Policies) != want {
			t.Errorf("agent %s: expected %d policies, got %d", id, want, len(r.Policies))
		}
	}
}

func TestPolicyResolver_FailureModesBlockExecution(t *testing.T) {
	// Tampered file hash must fail validation
	tmp := t.TempDir()
	polDir := filepath.Join(tmp, "policies")
	agDir := filepath.Join(tmp, "agents", "backend-developer")
	if err := os.MkdirAll(polDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(agDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(polDir, "clean-code.md"), []byte("# Clean Code\n\nPolicy ID: clean-code  \nVersion: 1.0.0  \n\n### CC-01 - Test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"agent.md", "behavior.md", "skills.md", "validators.md", "checklist.md", "examples.md"} {
		body := "ok"
		if f == "agent.md" {
			body = "---\nid: backend-developer\nversion: 1.2.0\n---\n[clean-code](../../policies/clean-code.md)\n"
		}
		if err := os.WriteFile(filepath.Join(agDir, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Wrong SHA-256
	badManifest := `{
  "schemaVersion": 1,
  "bundleVersion": "1.3.0",
  "integrity": {"algorithm": "SHA-256", "canonicalization": "UTF-8"},
  "policies": [{"id": "clean-code", "version": "1.0.0", "path": "policies/clean-code.md", "sha256": "0000000000000000000000000000000000000000000000000000000000000000"}],
  "bindings": {"backend-developer": {"agentVersion": "1.2.0", "requiredPolicies": [{"id": "clean-code", "version": "1.0.0"}]}}
}`
	if err := os.WriteFile(filepath.Join(tmp, "policy-manifest.json"), []byte(badManifest), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := NewPolicyResolver(tmp); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("expected hash mismatch error, got: %v", err)
	}

	// Path traversal attempt must fail
	traversalManifest := strings.ReplaceAll(badManifest, `"policies/clean-code.md"`, `"../escape.md"`)
	if err := os.WriteFile(filepath.Join(tmp, "policy-manifest.json"), []byte(traversalManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewPolicyResolver(tmp); err == nil || !strings.Contains(err.Error(), "unsafe policy path") {
		t.Fatalf("expected unsafe policy path error, got: %v", err)
	}

	// Duplicate JSON key must fail
	dupKeyManifest := `{"schemaVersion": 1, "schemaVersion": 1}`
	if err := os.WriteFile(filepath.Join(tmp, "policy-manifest.json"), []byte(dupKeyManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewPolicyResolver(tmp); err == nil || !strings.Contains(err.Error(), "duplicate JSON key") {
		t.Fatalf("expected duplicate JSON key error, got: %v", err)
	}
}
