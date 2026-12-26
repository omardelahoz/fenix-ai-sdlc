package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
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

// PipelineOptions configures an FDL end-to-end vertical slice run.
type PipelineOptions struct {
	FDLPath  string
	OutDir   string
	Provider contracts.AIProvider
	Agent    *agents.AgentSpec // Optional agent profile from fenix-system/agents
	NoCache  bool              // Disable SHA-256 artifact cache lookup
}

// PipelineResult summarizes a full End-to-End vertical slice execution.
type PipelineResult struct {
	Build                *BuildResult
	ArchitectureArtifact *ir.EngineeringArtifact
	ArchitectureJSONPath string
	BlueprintMDPath      string
	Handle               *contracts.ExecutionHandle
	CacheHit             bool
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

// RunPipeline executes the full vertical slice with SHA-256 artifact caching enabled.
func RunPipeline(ctx context.Context, fdlPath, outDir string, provider contracts.AIProvider) (*PipelineResult, error) {
	return RunPipelineWithOptions(ctx, PipelineOptions{
		FDLPath:  fdlPath,
		OutDir:   outDir,
		Provider: provider,
	})
}

// RunPipelineWithOptions executes the full vertical slice with optional caching and agent profile injection.
func RunPipelineWithOptions(ctx context.Context, opts PipelineOptions) (*PipelineResult, error) {
	outDir := opts.OutDir
	if outDir == "" {
		outDir = filepath.Join("_fenix", "artifacts")
	}

	buildRes, err := RunBuild(opts.FDLPath, outDir)
	if err != nil {
		return nil, err
	}

	provider := opts.Provider
	if provider == nil {
		provider = NewDryRunProvider()
	}

	// Check deterministic SHA-256 artifact cache before invoking AIProvider.
	if !opts.NoCache {
		cache := ir.NewArtifactCache(outDir)
		if cachedArt, cachedMD, hit := cache.LookupArchitecture(
			"architecture-ir.json",
			buildRes.Artifact.ID,
			buildRes.Artifact.Metadata.Hash,
			provider.ProviderName(),
		); hit {
			mdPath := filepath.Join(outDir, "architecture-blueprint.md")
			if cachedMD != "" {
				_ = os.WriteFile(mdPath, []byte(cachedMD), 0o644)
			}
			return &PipelineResult{
				Build:                buildRes,
				ArchitectureArtifact: cachedArt,
				ArchitectureJSONPath: filepath.Join(outDir, "architecture-ir.json"),
				BlueprintMDPath:      mdPath,
				Handle: &contracts.ExecutionHandle{
					PackageID:      "cached-" + cachedArt.ID,
					CurrentVersion: cachedArt.Version,
					Status:         "Completed",
					CurrentPhase:   "Completed",
					CacheHit:       true,
				},
				CacheHit: true,
			}, nil
		}
	}

	k := kernel.NewKernel()
	if err := k.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize kernel: %w", err)
	}
	defer k.Shutdown(ctx)

	proc := NewArchitectureProcessor(k, provider)
	if opts.Agent != nil {
		proc.WithSystemPrompt(opts.Agent.SystemPrompt())
	}

	out, err := proc.Process(ctx, ProcessorInput{
		SourceArtifact: buildRes.Artifact,
		IR:             buildRes.EngineeringIR,
	})
	if err != nil {
		return nil, err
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
		CacheHit:             false,
	}, nil
}
