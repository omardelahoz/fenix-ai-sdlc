package config

import (
	"path/filepath"
	"testing"
)

func TestConfig_SaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fenix.json")
	in := &Config{
		DefaultProvider: "codex-cli",
		DefaultModel:    "o3-mini",
	}

	if err := SaveFile(path, in); err != nil {
		t.Fatalf("SaveFile failed: %v", err)
	}

	out, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile failed: %v", err)
	}
	if out.DefaultProvider != "codex-cli" || out.DefaultModel != "o3-mini" {
		t.Errorf("unexpected loaded config: %+v", out)
	}
}

func TestDetectProviders_IncludesDryRunAndSubscriptions(t *testing.T) {
	statuses := DetectProviders()
	if len(statuses) < 7 {
		t.Fatalf("expected at least 7 provider entries, got %d", len(statuses))
	}

	foundCodex := false
	foundDryRun := false
	for _, s := range statuses {
		if s.Name == "codex-cli" && s.Mode == "subscription-cli" {
			foundCodex = true
		}
		if s.Name == "dry-run" && s.Available {
			foundDryRun = true
		}
	}
	if !foundCodex || !foundDryRun {
		t.Errorf("missing expected providers: codex=%v dryRun=%v", foundCodex, foundDryRun)
	}
}
