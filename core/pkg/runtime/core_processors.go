package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
)

// ProductIRPayload is the output payload of DiscoveryProcessor (SPEC-100 / SPEC-102).
type ProductIRPayload struct {
	ProductName     string   `json:"product_name"`
	Vision          string   `json:"vision"`
	Users           []string `json:"users"`
	Constraints     []string `json:"constraints"`
	FeatureNames    []string `json:"feature_names"`
	Provider        string   `json:"provider"`
	Model           string   `json:"model"`
	TokenCount      int      `json:"token_count"`
	SummaryMarkdown string   `json:"summary_markdown"`
}

// DiscoveryProcessor transforms a validated EngineeringIR into a ProductIR artifact.
type DiscoveryProcessor struct {
	kernel   *kernel.FenixKernel
	provider contracts.AIProvider
}

func NewDiscoveryProcessor(k *kernel.FenixKernel, provider contracts.AIProvider) *DiscoveryProcessor {
	if provider == nil {
		provider = NewDryRunProvider()
	}
	return &DiscoveryProcessor{kernel: k, provider: provider}
}

func (p *DiscoveryProcessor) Name() string    { return "com.fenix.discovery_processor" }
func (p *DiscoveryProcessor) Version() string { return "1.0.0" }

func (p *DiscoveryProcessor) Process(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
	if input.IR == nil || input.SourceArtifact == nil {
		return nil, fmt.Errorf("DiscoveryProcessor requires non-nil IR and SourceArtifact")
	}

	normalizedIR, err := input.IR.NormalizedJSON()
	if err != nil {
		return nil, err
	}

	handle, err := executeThroughKernel(ctx, p.kernel, p.provider, p.Name(), p.Version(), "ProductDiscovery",
		composeSystemPrompt(input.AgentPrompt, "You are the Fénix Product Discovery Processor. Summarize product vision, target users, business constraints, and high-level feature scope from the EngineeringIR JSON."),
		appendHumanFeedback(normalizedIR, input.HumanFeedback), input.SourceArtifact)
	if err != nil {
		return nil, err
	}

	users := make([]string, 0, len(input.IR.Product.Users))
	for _, u := range input.IR.Product.Users {
		users = append(users, u.Name)
	}
	constraints := make([]string, 0, len(input.IR.Product.Constraints))
	for _, c := range input.IR.Product.Constraints {
		if c.Value != "" {
			constraints = append(constraints, fmt.Sprintf("%s: %s", c.Name, c.Value))
		} else {
			constraints = append(constraints, c.Name)
		}
	}
	features := make([]string, 0, len(input.IR.Features))
	for _, f := range input.IR.Features {
		features = append(features, f.Name)
	}

	outText, model, tokens := extractHandleResult(handle)
	payload := ProductIRPayload{
		ProductName:     input.IR.Product.Name,
		Vision:          input.IR.Product.Vision,
		Users:           users,
		Constraints:     constraints,
		FeatureNames:    features,
		Provider:        p.provider.ProviderName(),
		Model:           model,
		TokenCount:      tokens,
		SummaryMarkdown: outText,
	}

	art, err := ir.NewArtifact(
		"ProductIR",
		"v1.0.0",
		fmt.Sprintf("Processor: %s@%s", p.Name(), p.Version()),
		ir.ArtifactRelations{
			DependsOn: mergeDependsOn(input.SourceArtifact.ID, input.UpstreamArtifactIDs),
		},
		payload,
	)
	if err != nil {
		return nil, err
	}

	return &ProcessorOutput{Artifact: art, Markdown: outText, Handle: handle}, nil
}

// RequirementsIRPayload is the output payload of RequirementsProcessor (SPEC-100 / SPEC-102).
type RequirementsIRPayload struct {
	ProductName        string             `json:"product_name"`
	TotalStories       int                `json:"total_stories"`
	TotalRequirements  int                `json:"total_requirements"`
	Requirements       []ir.RequirementIR `json:"requirements"`
	Provider           string             `json:"provider"`
	Model              string             `json:"model"`
	TokenCount         int                `json:"token_count"`
	SpecMarkdown       string             `json:"spec_markdown"`
}

// RequirementsProcessor transforms ProductIR/EngineeringIR into a strongly-typed RequirementsIR artifact.
type RequirementsProcessor struct {
	kernel   *kernel.FenixKernel
	provider contracts.AIProvider
}

func NewRequirementsProcessor(k *kernel.FenixKernel, provider contracts.AIProvider) *RequirementsProcessor {
	if provider == nil {
		provider = NewDryRunProvider()
	}
	return &RequirementsProcessor{kernel: k, provider: provider}
}

func (p *RequirementsProcessor) Name() string    { return "com.fenix.requirements_processor" }
func (p *RequirementsProcessor) Version() string { return "1.0.0" }

func (p *RequirementsProcessor) Process(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
	if input.IR == nil || input.SourceArtifact == nil {
		return nil, fmt.Errorf("RequirementsProcessor requires non-nil IR and SourceArtifact")
	}

	normalizedIR, err := input.IR.NormalizedJSON()
	if err != nil {
		return nil, err
	}

	handle, err := executeThroughKernel(ctx, p.kernel, p.provider, p.Name(), p.Version(), "RequirementsAnalysis",
		composeSystemPrompt(input.AgentPrompt, "You are the Fénix Requirements Processor. Extract traceable functional requirements, acceptance criteria, and verification tests from the EngineeringIR JSON."),
		appendHumanFeedback(normalizedIR, input.HumanFeedback), input.SourceArtifact)
	if err != nil {
		return nil, err
	}

	var allReqs []ir.RequirementIR
	totalStories := 0
	for _, f := range input.IR.Features {
		totalStories += len(f.Stories)
		for _, s := range f.Stories {
			allReqs = append(allReqs, s.Requirements...)
		}
	}

	outText, model, tokens := extractHandleResult(handle)
	payload := RequirementsIRPayload{
		ProductName:       input.IR.Product.Name,
		TotalStories:      totalStories,
		TotalRequirements: len(allReqs),
		Requirements:      allReqs,
		Provider:          p.provider.ProviderName(),
		Model:             model,
		TokenCount:        tokens,
		SpecMarkdown:      outText,
	}

	art, err := ir.NewArtifact(
		"RequirementsIR",
		"v1.0.0",
		fmt.Sprintf("Processor: %s@%s", p.Name(), p.Version()),
		ir.ArtifactRelations{
			DependsOn:  mergeDependsOn(input.SourceArtifact.ID, input.UpstreamArtifactIDs),
			Implements: collectRequirementIDs(input.IR),
		},
		payload,
	)
	if err != nil {
		return nil, err
	}

	return &ProcessorOutput{Artifact: art, Markdown: outText, Handle: handle}, nil
}

// DevelopmentIRPayload is the output payload of DevelopmentProcessor (SPEC-100 / SPEC-102).
type DevelopmentIRPayload struct {
	ProductName      string                       `json:"product_name"`
	TargetModules    []string                     `json:"target_modules"`
	TechStack        map[string]map[string]string `json:"tech_stack,omitempty"`
	Provider         string                       `json:"provider"`
	Model            string                       `json:"model"`
	TokenCount       int                          `json:"token_count"`
	PlanMarkdown     string                       `json:"plan_markdown"`
}

// DevelopmentProcessor transforms ArchitectureIR/EngineeringIR into a DevelopmentIR implementation plan.
type DevelopmentProcessor struct {
	kernel   *kernel.FenixKernel
	provider contracts.AIProvider
}

func NewDevelopmentProcessor(k *kernel.FenixKernel, provider contracts.AIProvider) *DevelopmentProcessor {
	if provider == nil {
		provider = NewDryRunProvider()
	}
	return &DevelopmentProcessor{kernel: k, provider: provider}
}

func (p *DevelopmentProcessor) Name() string    { return "com.fenix.development_processor" }
func (p *DevelopmentProcessor) Version() string { return "1.0.0" }

func (p *DevelopmentProcessor) Process(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
	if input.IR == nil || input.SourceArtifact == nil {
		return nil, fmt.Errorf("DevelopmentProcessor requires non-nil IR and SourceArtifact")
	}

	normalizedIR, err := input.IR.NormalizedJSON()
	if err != nil {
		return nil, err
	}

	handle, err := executeThroughKernel(ctx, p.kernel, p.provider, p.Name(), p.Version(), "DevelopmentPlanning",
		composeSystemPrompt(input.AgentPrompt, "You are the Fénix Development Processor. Produce a concrete module layout, service interfaces, persistence models, and test plan from the EngineeringIR JSON."),
		appendHumanFeedback(normalizedIR, input.HumanFeedback), input.SourceArtifact)
	if err != nil {
		return nil, err
	}

	modules := make([]string, 0, len(input.IR.Features))
	for _, f := range input.IR.Features {
		modules = append(modules, strings.ToLower(f.Name))
	}

	outText, model, tokens := extractHandleResult(handle)
	payload := DevelopmentIRPayload{
		ProductName:   input.IR.Product.Name,
		TargetModules: modules,
		TechStack:     input.IR.Implementation,
		Provider:      p.provider.ProviderName(),
		Model:         model,
		TokenCount:    tokens,
		PlanMarkdown:  outText,
	}

	art, err := ir.NewArtifact(
		"DevelopmentIR",
		"v1.0.0",
		fmt.Sprintf("Processor: %s@%s", p.Name(), p.Version()),
		ir.ArtifactRelations{
			DependsOn:  mergeDependsOn(input.SourceArtifact.ID, input.UpstreamArtifactIDs),
			Implements: collectRequirementIDs(input.IR),
		},
		payload,
	)
	if err != nil {
		return nil, err
	}

	return &ProcessorOutput{Artifact: art, Markdown: outText, Handle: handle}, nil
}

func executeThroughKernel(
	ctx context.Context,
	k *kernel.FenixKernel,
	provider contracts.AIProvider,
	procName, procVersion, taskType, systemMsg, normalizedIR string,
	sourceArt *ir.EngineeringArtifact,
) (*contracts.ExecutionHandle, error) {
	prompt := contracts.Prompt{
		SystemMessage: systemMsg,
		UserMessage:   normalizedIR,
	}

	exec := func(execCtx context.Context, pkg *contracts.ExecutionPackage) (*contracts.ExecutionResult, error) {
		resp, chatErr := provider.Chat(execCtx, prompt)
		if chatErr != nil {
			return nil, chatErr
		}
		return &contracts.ExecutionResult{
			Output:     resp.Text,
			Model:      resp.Model,
			TokenCount: resp.TokenCount,
			Metadata:   resp.Metadata,
		}, nil
	}

	seq := pkgCounter.Add(1)
	pkg := &contracts.ExecutionPackage{
		Metadata: contracts.PackageMetadata{
			ID:            fmt.Sprintf("pkg-%s-%d", taskType, seq),
			Version:       "v1",
			SchemaVersion: "1.0",
			KernelVersion: "0.1.0",
			TraceID:       fmt.Sprintf("trace-%d-%d", time.Now().UnixNano(), seq),
			CorrelationID: sourceArt.ID,
		},
		Task: contracts.TaskDescriptor{
			ID:   fmt.Sprintf("task-%s-%d", taskType, seq),
			Type: taskType,
		},
		Executor: contracts.ExecutorDescriptor{
			ID:           procName,
			Type:         "Processor",
			Version:      procVersion,
			Capabilities: []string{"reasoning"},
		},
		Snapshot: contracts.ExecutionSnapshot{
			MemoryReferences: []string{sourceArt.ID, sourceArt.Metadata.Hash},
		},
		Policies: contracts.ExecutionPolicies{
			MaxTokens: 16000,
			RetryPolicy: contracts.RetryConfig{
				MaxRetries:      2,
				BackoffStrategy: "exponential",
			},
		},
		Resources: contracts.ResourceAllocation{
			Provider:        provider.ProviderName(),
			EstimatedTokens: len(normalizedIR) / 4,
			ReservedTokens:  4096,
			Priority:        1,
			Deadline:        time.Now().Add(5 * time.Minute),
		},
		Contracts: contracts.Contracts{
			ExpectedFormat: "markdown",
		},
	}

	return k.ExecuteWith(ctx, pkg, exec)
}

func extractHandleResult(h *contracts.ExecutionHandle) (string, string, int) {
	if h == nil || h.Result == nil {
		return "", "", 0
	}
	return h.Result.Output, h.Result.Model, h.Result.TokenCount
}

func mergeDependsOn(sourceID string, upstream []string) []string {
	seen := make(map[string]bool)
	var deps []string
	if sourceID != "" {
		seen[sourceID] = true
		deps = append(deps, sourceID)
	}
	for _, id := range upstream {
		if id != "" && !seen[id] {
			seen[id] = true
			deps = append(deps, id)
		}
	}
	return deps
}
