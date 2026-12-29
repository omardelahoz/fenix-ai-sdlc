package runtime

import (
	"context"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/readiness"
)

func TestSynthesizePlan_WiresRigorProfileAndDefinitionAudit(t *testing.T) {
	root := t.TempDir()
	orch := &DynamicOrchestrator{SystemAgentsDir: testSystemAgentsDir()}

	plan, err := orch.SynthesizePlan(context.Background(), OrchestrateRequest{
		ProjectName: "NewApp",
		ProjectRoot: root,
		Title:       "Sistema de reservas",
		Description: "App web nueva",
	})
	if err != nil {
		t.Fatalf("SynthesizePlan failed: %v", err)
	}
	if plan.RigorProfile == nil || plan.RigorProfile.Track != readiness.TrackDeep || plan.DefinitionRound != 1 {
		t.Fatalf("expected Deep rigor profile at round 1, got rigor=%+v round=%d", plan.RigorProfile, plan.DefinitionRound)
	}

	reqIdx, auditIdx, archIdx := -1, -1, -1
	for i, st := range plan.Steps {
		switch st.StageName {
		case "Requirements":
			reqIdx = i
		case "DefinitionAudit":
			auditIdx = i
			if st.AgentID != "solution-architect" || !st.RequiresHumanGate {
				t.Fatalf("expected DefinitionAudit to use solution-architect with human gate, got %+v", st)
			}
		case "Architecture":
			archIdx = i
		}
	}
	if reqIdx < 0 || auditIdx != reqIdx+1 || archIdx != auditIdx+1 {
		t.Fatalf("expected order Requirements -> DefinitionAudit -> Architecture, got req=%d audit=%d arch=%d", reqIdx, auditIdx, archIdx)
	}

	// Continuity artifacts include rigor track, round, and readiness summary
	plan.Readiness = readiness.EvaluateDefinitionDocs(root, *plan.RigorProfile, 1, "", false, false)
	roadmap, err := WriteExecutionRoadmap(plan, nil)
	if err != nil {
		t.Fatalf("WriteExecutionRoadmap failed: %v", err)
	}
	if !strings.Contains(roadmap, "Rigor Track:") || !strings.Contains(roadmap, "DEF-01") || !strings.Contains(roadmap, "DEF-08") {
		t.Fatalf("expected ROADMAP.md to include rigor track and DEF-01..DEF-08, got:\n%s", roadmap)
	}
}

func TestParseDefinitionAuditVerdict_FailClosed(t *testing.T) {
	if !ParseDefinitionAuditVerdict("VERDICT: PASS\nAll controls DEF-01..DEF-07 verified.") {
		t.Fatalf("expected explicit VERDICT: PASS to return true")
	}
	if !ParseDefinitionAuditVerdict("VEREDICTO: PASS — lista para arquitectura") {
		t.Fatalf("expected explicit VEREDICTO: PASS to return true")
	}
	for _, s := range []string{
		"",
		"Looks mostly okay maybe",
		"VERDICT: FAIL - missing out of scope",
		"VERDICT: PASS but REQUEST CHANGES on NFRs",
		"VEREDICTO: FAIL",
		"No aprobado por vacíos críticos",
	} {
		if ParseDefinitionAuditVerdict(s) {
			t.Fatalf("expected fail-closed false for %q", s)
		}
	}
}
