package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/parser"
)

// BuildResult summarizes the output of compiling an FDL file to EngineeringIR.
type BuildResult struct {
	EngineeringIR     *ir.EngineeringIR
	Artifact          *ir.EngineeringArtifact
	ArtifactPath      string
	ValidationSummary string
}

// PipelineResult summarizes a full End-to-End vertical slice execution.
type PipelineResult struct {
	Build                *BuildResult
	ArchitectureArtifact *ir.EngineeringArtifact
	ArchitectureJSONPath string
	BlueprintMDPath      string
	Handle               *contracts.ExecutionHandle
}

// RunBuild parses, validates, lowers an FDL file into a SPEC-110 EngineeringIR artifact,
// and writes it to <outDir>/engineering-ir.json.
func RunBuild(fdlPath, outDir string) (*BuildResult, error) {
	valRes, err := parser.ValidateFile(fdlPath)
	if err != nil {
		return nil, err
	}
	if valRes.Language != parser.LangFDL {
		return nil, fmt.Errorf("expected an .fdl file, got %s", valRes.Language)
	}
	if valRes.HasErrors() {
		return nil, fmt.Errorf("validation failed for %s: %s", fdlPath, valRes.Diagnostics[0].String())
	}

	doc, ok := valRes.Node.(*grammar.DocumentNode)
	if !ok {
		return nil, fmt.Errorf("unexpected AST root type %T", valRes.Node)
	}

	art, engIR, err := ir.BuildEngineeringIRArtifact(doc)
	if err != nil {
		return nil, err
	}

	if outDir == "" {
		outDir = filepath.Join("_fenix", "artifacts")
	}

	artPath, err := ir.WriteArtifact(outDir, "engineering-ir.json", art)
	if err != nil {
		return nil, err
	}

	return &BuildResult{
		EngineeringIR:     engIR,
		Artifact:          art,
		ArtifactPath:      artPath,
		ValidationSummary: valRes.Summary,
	}, nil
}

// RunPipeline executes the full vertical slice:
// FDL -> Parser/Validator -> EngineeringIR -> FenixKernel + ArchitectureProcessor -> Artifacts on disk.
func RunPipeline(ctx context.Context, fdlPath, outDir string, provider contracts.AIProvider) (*PipelineResult, error) {
	buildRes, err := RunBuild(fdlPath, outDir)
	if err != nil {
		return nil, err
	}

	k := kernel.NewKernel()
	if err := k.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize kernel: %w", err)
	}
	defer k.Shutdown(ctx)

	proc := NewArchitectureProcessor(k, provider)
	out, err := proc.Process(ctx, ProcessorInput{
		SourceArtifact: buildRes.Artifact,
		IR:             buildRes.EngineeringIR,
	})
	if err != nil {
		return nil, err
	}

	if outDir == "" {
		outDir = filepath.Join("_fenix", "artifacts")
	}

	archJSONPath, err := ir.WriteArtifact(outDir, "architecture-ir.json", out.Artifact)
	if err != nil {
		return nil, err
	}

	mdPath := filepath.Join(outDir, "architecture-blueprint.md")
	if err := os.WriteFile(mdPath, []byte(out.Markdown), 0o644); err != nil {
		return nil, fmt.Errorf("failed to write blueprint markdown %s: %w", mdPath, err)
	}

	return &PipelineResult{
		Build:                buildRes,
		ArchitectureArtifact: out.Artifact,
		ArchitectureJSONPath: archJSONPath,
		BlueprintMDPath:      mdPath,
		Handle:               out.Handle,
	}, nil
}
