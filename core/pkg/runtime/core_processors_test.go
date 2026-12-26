package runtime

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
)

func TestCoreProcessors_FullMultiIRChain(t *testing.T) {
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	outDir := t.TempDir()

	buildRes, err := RunBuild(fdlPath, outDir)
	if err != nil {
		t.Fatalf("RunBuild failed: %v", err)
	}

	k := kernel.NewKernel()
	if err := k.Initialize(context.Background()); err != nil {
		t.Fatalf("kernel init failed: %v", err)
	}
	defer k.Shutdown(context.Background())

	ctx := context.Background()
	provider := NewDryRunProvider()

	// 1. DiscoveryProcessor -> ProductIR
	discOut, err := NewDiscoveryProcessor(k, provider).Process(ctx, ProcessorInput{
		SourceArtifact: buildRes.Artifact,
		IR:             buildRes.EngineeringIR,
	})
	if err != nil {
		t.Fatalf("DiscoveryProcessor failed: %v", err)
	}
	if discOut.Artifact.Type != "ProductIR" {
		t.Errorf("got type %q, want ProductIR", discOut.Artifact.Type)
	}

	// 2. RequirementsProcessor -> RequirementsIR (depends on ProductIR)
	reqOut, err := NewRequirementsProcessor(k, provider).Process(ctx, ProcessorInput{
		SourceArtifact:      buildRes.Artifact,
		IR:                  buildRes.EngineeringIR,
		UpstreamArtifactIDs: []string{discOut.Artifact.ID},
	})
	if err != nil {
		t.Fatalf("RequirementsProcessor failed: %v", err)
	}
	if reqOut.Artifact.Type != "RequirementsIR" {
		t.Errorf("got type %q, want RequirementsIR", reqOut.Artifact.Type)
	}
	if !containsString(reqOut.Artifact.Relations.DependsOn, discOut.Artifact.ID) {
		t.Errorf("RequirementsIR must depend on ProductIR %s, got %v", discOut.Artifact.ID, reqOut.Artifact.Relations.DependsOn)
	}

	// 3. ArchitectureProcessor -> ArchitectureIR (depends on RequirementsIR)
	archOut, err := NewArchitectureProcessor(k, provider).Process(ctx, ProcessorInput{
		SourceArtifact:      buildRes.Artifact,
		IR:                  buildRes.EngineeringIR,
		UpstreamArtifactIDs: []string{reqOut.Artifact.ID},
	})
	if err != nil {
		t.Fatalf("ArchitectureProcessor failed: %v", err)
	}
	if archOut.Artifact.Type != "ArchitectureIR" {
		t.Errorf("got type %q, want ArchitectureIR", archOut.Artifact.Type)
	}
	if !containsString(archOut.Artifact.Relations.DependsOn, reqOut.Artifact.ID) {
		t.Errorf("ArchitectureIR must depend on RequirementsIR %s, got %v", reqOut.Artifact.ID, archOut.Artifact.Relations.DependsOn)
	}

	// 4. DevelopmentProcessor -> DevelopmentIR (depends on ArchitectureIR)
	devOut, err := NewDevelopmentProcessor(k, provider).Process(ctx, ProcessorInput{
		SourceArtifact:      buildRes.Artifact,
		IR:                  buildRes.EngineeringIR,
		UpstreamArtifactIDs: []string{archOut.Artifact.ID},
	})
	if err != nil {
		t.Fatalf("DevelopmentProcessor failed: %v", err)
	}
	if devOut.Artifact.Type != "DevelopmentIR" {
		t.Errorf("got type %q, want DevelopmentIR", devOut.Artifact.Type)
	}
	if !containsString(devOut.Artifact.Relations.DependsOn, archOut.Artifact.ID) {
		t.Errorf("DevelopmentIR must depend on ArchitectureIR %s, got %v", archOut.Artifact.ID, devOut.Artifact.Relations.DependsOn)
	}
}

func TestResumeWDL_SuspendApproveAndCompleteMultiGate(t *testing.T) {
	wdlPath := filepath.Join("..", "..", "..", "fenix-examples", "wdl", "standard-saas-development.wdl")
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	outDir := t.TempDir()

	// Run 1: suspends at Gate 1 (Architecture stage, 3 stages completed/suspended)
	rep1, err := RunWDL(context.Background(), WDLRunOptions{
		WDLPath:     wdlPath,
		FDLPath:     fdlPath,
		EventName:   "ProductUpdated",
		OutDir:      outDir,
		GateHandler: SuspendOnGateHandler,
	})
	if err != nil {
		t.Fatalf("initial RunWDL failed: %v", err)
	}
	if rep1.Status != "Suspended" || rep1.SuspendedStage != "Architecture" {
		t.Fatalf("expected Suspended at Architecture, got status=%q stage=%q", rep1.Status, rep1.SuspendedStage)
	}
	if rep1.PendingGate == nil || rep1.PendingGate.GateName != "HumanApproval" {
		t.Fatalf("expected PendingGate HumanApproval, got %+v", rep1.PendingGate)
	}

	// Verify stage artifact chaining persisted on disk (RequirementsProcessor -> ArchitectureProcessor)
	archStageArt, err := ir.ReadArtifact(filepath.Join(outDir, "stage-architectureprocessor.json"))
	if err != nil {
		t.Fatalf("expected stage-architectureprocessor.json: %v", err)
	}
	if len(archStageArt.Relations.DependsOn) < 2 {
		t.Errorf("expected ArchitectureProcessor artifact to chain upstream Requirements artifact, got depends_on=%v", archStageArt.Relations.DependsOn)
	}

	// Run 2: approve Architecture gate -> runs Development, Testing, QualityAssurance and suspends at Gate 2 (QualityAssurance)
	rep2, err := ResumeWDL(context.Background(), ResumeOptions{
		ReportPath: rep1.ArtifactPath,
		ApprovedBy: "SolutionArchitect",
		Comment:    "Architecture approved",
	})
	if err != nil {
		t.Fatalf("first ResumeWDL failed: %v", err)
	}
	if rep2.Status != "Suspended" || rep2.SuspendedStage != "QualityAssurance" {
		t.Fatalf("expected Suspended at QualityAssurance, got status=%q stage=%q", rep2.Status, rep2.SuspendedStage)
	}
	if len(rep2.Stages) != 6 {
		t.Errorf("expected 6 stages reached, got %d", len(rep2.Stages))
	}

	// Run 3: approve QualityAssurance gate -> runs Deployment and completes!
	rep3, err := ResumeWDL(context.Background(), ResumeOptions{
		ReportPath: rep2.ArtifactPath,
		ApprovedBy: "TechLead",
		Comment:    "QA approved",
	})
	if err != nil {
		t.Fatalf("second ResumeWDL failed: %v", err)
	}
	if rep3.Status != "Completed" {
		t.Fatalf("expected Completed after final approval, got %q", rep3.Status)
	}
	if len(rep3.Stages) != 7 || rep3.Stages[6].StageName != "Deployment" {
		t.Fatalf("expected all 7 stages ending with Deployment, got %d stages", len(rep3.Stages))
	}
}

func containsString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}
