package validators

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvaluateGateReadiness_BlocksFailNotRunAndUnjustifiedNA(t *testing.T) {
	// Mandatory FAIL blocks
	err := EvaluateGateReadiness([]ValidationEvidence{
		{ValidatorID: "Build", ControlID: "QG-01", Status: StatusFail, Reason: "compile error", Mandatory: true},
	})
	if err == nil || !strings.Contains(err.Error(), "FAIL") {
		t.Fatalf("expected FAIL to block gate, got: %v", err)
	}

	// Mandatory NOT RUN blocks
	err = EvaluateGateReadiness([]ValidationEvidence{
		{ValidatorID: "UnitTests", ControlID: "TST-01", Status: StatusNotRun, Reason: "runner unavailable", Mandatory: true},
	})
	if err == nil || !strings.Contains(err.Error(), "NOT RUN") {
		t.Fatalf("expected NOT RUN to block gate, got: %v", err)
	}

	// Mandatory N/A without reason blocks
	err = EvaluateGateReadiness([]ValidationEvidence{
		{ValidatorID: "Coverage", ControlID: "TST-02", Status: StatusNA, Reason: "", Mandatory: true},
	})
	if err == nil || !strings.Contains(err.Error(), "explicit reason") {
		t.Fatalf("expected unjustified N/A to block gate, got: %v", err)
	}

	// PASS + justified N/A succeeds
	err = EvaluateGateReadiness([]ValidationEvidence{
		{ValidatorID: "Deliverable", ControlID: "QG-01", Status: StatusPass, Mandatory: true},
		{ValidatorID: "Coverage", ControlID: "TST-02", Status: StatusNA, Reason: "non-code analysis stage", Mandatory: true},
	})
	if err != nil {
		t.Fatalf("expected PASS + justified N/A to succeed, got: %v", err)
	}
}

func TestSecretsScanValidator_DetectsHardcodedSecrets(t *testing.T) {
	tmp := t.TempDir()
	cleanFile := filepath.Join(tmp, "clean.md")
	dirtyFile := filepath.Join(tmp, "dirty.md")
	_ = os.WriteFile(cleanFile, []byte("# Architecture\nUse env var `DATABASE_URL`."), 0o644)
	_ = os.WriteFile(dirtyFile, []byte("config:\n  key: sk-1234567890abcdefghijklmnop\n"), 0o644)

	v := &SecretsScanValidator{}
	evClean := v.Run(context.Background(), ValidationContext{StageName: "Design", DeliverablePath: cleanFile})
	if evClean.Status != StatusPass {
		t.Fatalf("expected PASS on clean file, got %+v", evClean)
	}

	evDirty := v.Run(context.Background(), ValidationContext{StageName: "Design", DeliverablePath: dirtyFile})
	if evDirty.Status != StatusFail {
		t.Fatalf("expected FAIL on secret leak, got %+v", evDirty)
	}
}
