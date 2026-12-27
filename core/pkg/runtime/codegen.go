package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/brownfield"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/codegen"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
)

// CodeGenOptions configures real source code generation from an FDL specification.
type CodeGenOptions struct {
	FDLPath            string
	OutDir             string // Artifact output directory (default: _fenix/artifacts)
	TargetDir          string // Target directory for generated source code (default: _fenix/generated/<product>)
	Provider           contracts.AIProvider
	Agent              *agents.AgentSpec
	Apply              bool   // When false, only computes a dry-run preview without writing source files
	RepairError        string // Optional compiler/test failure output for bounded self-healing
	RepairAttempt      int    // 1-indexed self-healing attempt number
	RepoContext        string // Optional brownfield repository summary injected into the prompt
	UseBrownfieldPatch bool   // When true and Apply=true, isolates edits onto a fenix/<branch> Git branch
	BrownfieldBranch   string // Optional branch slug for brownfield patch mode
}

// CodeGenResult summarizes a code generation run.
type CodeGenResult struct {
	Build        *BuildResult
	Bundle       *codegen.CodeBundle
	Artifact     *ir.EngineeringArtifact
	ArtifactPath string
	TargetDir    string
	BranchName   string
	DiffStat     string
	Changes      []codegen.FileChange
	Applied      bool
	Handle       *contracts.ExecutionHandle
}

// RunGenerate compiles an FDL file into EngineeringIR, generates a structured CodeBundle
// through the Fénix Kernel + AIProvider (or deterministic Go scaffold in dry-run mode),
// persists CodeBundleIR, and previews or writes the files safely to TargetDir.
func RunGenerate(ctx context.Context, opts CodeGenOptions) (*CodeGenResult, error) {
	outDir := opts.OutDir
	if outDir == "" {
		outDir = filepath.Join("_fenix", "artifacts")
	}

	buildRes, err := RunBuild(opts.FDLPath, outDir)
	if err != nil {
		return nil, err
	}

	targetDir := opts.TargetDir
	if targetDir == "" {
		targetDir = filepath.Join("_fenix", "generated", strings.ToLower(buildRes.EngineeringIR.Product.Name))
	}

	provider := opts.Provider
	if provider == nil {
		provider = NewDryRunProvider()
	}

	k := kernel.NewKernel()
	if err := k.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize kernel: %w", err)
	}
	defer k.Shutdown(ctx)

	var bundle *codegen.CodeBundle
	var handle *contracts.ExecutionHandle

	if provider.ProviderName() == "dry-run" {
		// Deterministic offline Go scaffold executed through the Kernel for traceability.
		b := codegen.BuildDeterministicGoScaffold(buildRes.EngineeringIR)
		rawJSON, _ := json.Marshal(b)
		deterministicProvider := &staticProvider{
			name:  "dry-run",
			model: "fenix-go-scaffold-v1",
			text:  string(rawJSON),
		}
		handle, err = executeThroughKernel(ctx, k, deterministicProvider,
			"com.fenix.code_emitter", "1.0.0", "GenerateCode",
			"Deterministic Go scaffold emitter", string(rawJSON), buildRes.Artifact)
		if err != nil {
			return nil, err
		}
		bundle = b
	} else {
		normalizedIR, serErr := buildRes.EngineeringIR.NormalizedJSON()
		if serErr != nil {
			return nil, serErr
		}

		sysMsg := `You are the Fénix Code Emitter. Given a normalized EngineeringIR JSON specification, generate a clean, compiling starter codebase.
Return ONLY a valid JSON object matching this exact schema (no extra commentary):
{
  "product_name": "<ProductName>",
  "summary": "<short summary>",
  "files": [
    {
      "path": "relative/path/to/file.ext",
      "language": "go|ts|sql|markdown",
      "purpose": "<what this file does>",
      "content": "<full file contents>"
    }
  ]
}
Rules:
- Use only relative paths (no leading slash, no "..", no ".git").
- Include go.mod or package.json, domain models, service handlers, and unit tests.`

		if opts.Agent != nil {
			sysMsg = opts.Agent.SystemPrompt() + "\n\n" + sysMsg
		}

		userPayload := normalizedIR
		if strings.TrimSpace(opts.RepoContext) != "" {
			userPayload = strings.TrimSpace(opts.RepoContext) + "\n\n### Specification (EngineeringIR)\n" + userPayload
		}
		if strings.TrimSpace(opts.RepairError) != "" {
			userPayload += fmt.Sprintf("\n\n### Automated Build / Test Failure to Fix (Self-Healing Attempt %d)\nFix the root cause of the following real build/test failure without weakening tests or removing assertions, and return the complete corrected CodeBundle JSON:\n%s\n", opts.RepairAttempt, strings.TrimSpace(opts.RepairError))
		}

		handle, err = executeThroughKernel(ctx, k, provider,
			"com.fenix.code_emitter", "1.0.0", "GenerateCode",
			sysMsg, userPayload, buildRes.Artifact)
		if err != nil {
			return nil, err
		}

		outText, _, _ := extractHandleResult(handle)
		bundle, err = codegen.ParseCodeBundle(outText)
		if err != nil {
			return nil, fmt.Errorf("provider %q returned invalid CodeBundle: %w", provider.ProviderName(), err)
		}
		if bundle.ProductName == "" {
			bundle.ProductName = buildRes.EngineeringIR.Product.Name
		}
	}

	art, err := ir.NewArtifact(
		"CodeBundleIR",
		"v1.0.0",
		"Emitter: com.fenix.code_emitter@1.0.0",
		ir.ArtifactRelations{
			DependsOn:  []string{buildRes.Artifact.ID},
			Implements: collectRequirementIDs(buildRes.EngineeringIR),
		},
		bundle,
	)
	if err != nil {
		return nil, err
	}

	artPath, err := ir.WriteArtifact(outDir, "code-bundle-ir.json", art)
	if err != nil {
		return nil, err
	}

	var changes []codegen.FileChange
	var branchName, diffStat string
	if opts.UseBrownfieldPatch {
		patchRes, pErr := brownfield.ApplyChangesOnBranch(ctx, brownfield.PatchOptions{
			RepoDir:    targetDir,
			BranchSlug: opts.BrownfieldBranch,
			Bundle:     bundle,
			Apply:      opts.Apply,
		})
		if pErr != nil {
			return nil, pErr
		}
		changes = patchRes.Changes
		branchName = patchRes.BranchName
		diffStat = patchRes.DiffStat
	} else if opts.Apply {
		changes, err = codegen.ApplyBundle(targetDir, bundle)
	} else {
		changes, err = codegen.WritePlan(targetDir, bundle)
	}
	if err != nil {
		return nil, err
	}

	return &CodeGenResult{
		Build:        buildRes,
		Bundle:       bundle,
		Artifact:     art,
		ArtifactPath: artPath,
		TargetDir:    targetDir,
		BranchName:   branchName,
		DiffStat:     diffStat,
		Changes:      changes,
		Applied:      opts.Apply,
		Handle:       handle,
	}, nil
}

type staticProvider struct {
	name  string
	model string
	text  string
}

func (s *staticProvider) ProviderName() string      { return s.name }
func (s *staticProvider) AvailableModels() []string { return []string{s.model} }
func (s *staticProvider) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	return contracts.Response{Text: s.text, Model: s.model, FinishReason: "stop", TokenCount: len(s.text) / 4}, nil
}
func (s *staticProvider) Stream(ctx context.Context, prompt contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 1)
	ch <- s.text
	close(ch)
	return ch, nil
}
