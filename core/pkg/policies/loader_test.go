package policies

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAllPolicies_FenixSystem(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "fenix-system", "policies")
	list, err := LoadAllPolicies(dir)
	if err != nil {
		t.Fatalf("LoadAllPolicies failed: %v", err)
	}

	if len(list) != 17 {
		t.Fatalf("expected 17 shared policies, got %d", len(list))
	}

	section := ComposePromptSection(list[:2])
	if !strings.Contains(section, "Shared Engineering Policies") {
		t.Errorf("unexpected composed policy prompt: %s", section)
	}
}

func TestLoadLayeredPolicies_ProjectOverrideAndCustom(t *testing.T) {
	sysDir := filepath.Join("..", "..", "..", "fenix-system", "policies")
	projDir := t.TempDir()

	// Custom project policy
	if err := os.WriteFile(filepath.Join(projDir, "hipaa-compliance.md"), []byte("---\nid: hipaa-compliance\nname: HIPAA Compliance\nseverity: required\napplies_to:\n  - all\n---\nNever store PHI in plain logs.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Override base git-standards
	if err := os.WriteFile(filepath.Join(projDir, "git-standards.md"), []byte("---\nid: git-standards\nname: Acme Git Standards\nseverity: required\napplies_to:\n  - all\n---\nPrefix commits with JIRA ticket ID.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	layered, err := LoadLayeredPolicies(sysDir, projDir)
	if err != nil {
		t.Fatalf("LoadLayeredPolicies failed: %v", err)
	}
	if len(layered) != 18 {
		t.Fatalf("expected 18 layered policies (17 base + 1 custom), got %d", len(layered))
	}

	var foundCustom, foundOverride bool
	for _, p := range layered {
		if p.ID == "hipaa-compliance" && p.SourceLayer == "project" {
			foundCustom = true
		}
		if p.ID == "git-standards" && p.Name == "Acme Git Standards" && p.SourceLayer == "project" {
			foundOverride = true
		}
	}
	if !foundCustom || !foundOverride {
		t.Fatalf("expected custom policy and project override, got custom=%v override=%v", foundCustom, foundOverride)
	}
}
