package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
)

// ProcessorInput provides the validated EngineeringIR, its source artifact,
// upstream stage artifact IDs (SPEC-110), optional resolved agent instructions,
// and optional human reviewer feedback when re-running a stage after a Gate change request.
type ProcessorInput struct {
	SourceArtifact      *ir.EngineeringArtifact
	IR                  *ir.EngineeringIR
	UpstreamArtifactIDs []string
	AgentID             string
	AgentPrompt         string
	HumanFeedback       string
}

func composeSystemPrompt(agentPrompt, basePrompt string) string {
	ap := strings.TrimSpace(agentPrompt)
	if ap == "" {
		return basePrompt
	}
	return ap + "\n\n" + basePrompt
}

func appendHumanFeedback(userMsg, feedback string) string {
	fb := strings.TrimSpace(feedback)
	if fb == "" {
		return userMsg
	}
	return userMsg + "\n\n### Human Reviewer Feedback (MUST ADDRESS)\n" + fb + "\n"
}

// ProcessorOutput contains the resulting EngineeringArtifact, optional Markdown deliverable,
// and the Kernel ExecutionHandle for traceability.
type ProcessorOutput struct {
	Artifact *ir.EngineeringArtifact
	Markdown string
	Handle   *contracts.ExecutionHandle
}

// Processor defines an Engineering Runtime processor (SPEC-100).
type Processor interface {
	Name() string
	Version() string
	Process(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error)
}

// ArchitectureBlueprintPayload is the strongly-typed payload of an ArchitectureIR artifact.
type ArchitectureBlueprintPayload struct {
	ProductName       string                       `json:"product_name"`
	SourceIRHash      string                       `json:"source_ir_hash"`
	Provider          string                       `json:"provider"`
	Model             string                       `json:"model"`
	TokenCount        int                          `json:"token_count"`
	Components        []string                     `json:"components"`
	TechStack         map[string]map[string]string `json:"tech_stack,omitempty"`
	BlueprintMarkdown string                       `json:"blueprint_markdown"`
}

// ArchitectureProcessor compiles a normalized EngineeringIR into an ArchitectureIR artifact
// by dispatching an ExecutionPackage through the Fénix Kernel and an AIProvider.
type ArchitectureProcessor struct {
	kernel       *kernel.FenixKernel
	provider     contracts.AIProvider
	systemPrompt string
}

// NewArchitectureProcessor creates a new ArchitectureProcessor.
// If provider is nil, a deterministic DryRunProvider is used.
func NewArchitectureProcessor(k *kernel.FenixKernel, provider contracts.AIProvider) *ArchitectureProcessor {
	if provider == nil {
		provider = NewDryRunProvider()
	}
	return &ArchitectureProcessor{
		kernel:   k,
		provider: provider,
	}
}

// WithSystemPrompt overrides or augments the default system prompt (e.g., from an AgentSpec).
func (p *ArchitectureProcessor) WithSystemPrompt(prompt string) *ArchitectureProcessor {
	p.systemPrompt = prompt
	return p
}

func (p *ArchitectureProcessor) Name() string    { return "com.fenix.architecture_processor" }
func (p *ArchitectureProcessor) Version() string { return "1.0.0" }

// Process executes the ArchitectureProcessor cognitive pipeline through the Fénix Kernel.
func (p *ArchitectureProcessor) Process(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
	if input.IR == nil || input.SourceArtifact == nil {
		return nil, fmt.Errorf("processor input requires non-nil IR and SourceArtifact")
	}

	normalizedIR, err := input.IR.NormalizedJSON()
	if err != nil {
		return nil, fmt.Errorf("failed to serialize EngineeringIR: %w", err)
	}

	sysMsg := "You are the Fénix Architecture Processor. Given a normalized EngineeringIR JSON specification, produce a clear, deterministic software architecture blueprint in Markdown covering system components, data storage, APIs, constraints, and implementation stack."
	if p.systemPrompt != "" {
		sysMsg = p.systemPrompt + "\n\n" + sysMsg
	} else if input.AgentPrompt != "" {
		sysMsg = composeSystemPrompt(input.AgentPrompt, sysMsg)
	}

	prompt := contracts.Prompt{
		SystemMessage: sysMsg,
		UserMessage:   appendHumanFeedback(normalizedIR, input.HumanFeedback),
	}

	exec := func(execCtx context.Context, pkg *contracts.ExecutionPackage) (*contracts.ExecutionResult, error) {
		resp, chatErr := p.provider.Chat(execCtx, prompt)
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

	pkg := &contracts.ExecutionPackage{
		Metadata: contracts.PackageMetadata{
			ID:            fmt.Sprintf("pkg-arch-%s-%d", input.SourceArtifact.ID, time.Now().UnixNano()),
			Version:       "v1",
			SchemaVersion: "1.0",
			KernelVersion: "0.1.0",
			TraceID:       fmt.Sprintf("trace-%d", time.Now().UnixNano()),
			CorrelationID: input.SourceArtifact.ID,
		},
		Task: contracts.TaskDescriptor{
			ID:   "task-architecture-blueprint",
			Type: "GenerateArchitecture",
		},
		Executor: contracts.ExecutorDescriptor{
			ID:           p.Name(),
			Type:         "Processor",
			Version:      p.Version(),
			Capabilities: []string{"reasoning", "architecture"},
		},
		Snapshot: contracts.ExecutionSnapshot{
			AstNodes:         []string{input.IR.Product.ID},
			MemoryReferences: []string{input.SourceArtifact.ID, input.SourceArtifact.Metadata.Hash},
		},
		Policies: contracts.ExecutionPolicies{
			MaxTokens:           16000,
			MaxFiles:            50,
			MaxAstDepth:         32,
			CompressionStrategy: "none",
			RetryPolicy: contracts.RetryConfig{
				MaxRetries:      2,
				BackoffStrategy: "exponential",
			},
		},
		Resources: contracts.ResourceAllocation{
			Provider:        p.provider.ProviderName(),
			EstimatedTokens: len(normalizedIR) / 4,
			ReservedTokens:  8192,
			Priority:        1,
			Deadline:        time.Now().Add(5 * time.Minute),
		},
		Contracts: contracts.Contracts{
			ExpectedFormat:  "markdown",
			ValidationRules: []string{"non_empty_output"},
		},
	}

	handle, err := p.kernel.ExecuteWith(ctx, pkg, exec)
	if err != nil {
		return nil, fmt.Errorf("kernel execution failed: %w", err)
	}

	var markdown, model string
	var tokens int
	if handle.Result != nil {
		markdown = handle.Result.Output
		model = handle.Result.Model
		tokens = handle.Result.TokenCount
	}

	components := collectUniqueComponents(input.IR)
	reqIDs := collectRequirementIDs(input.IR)

	payload := ArchitectureBlueprintPayload{
		ProductName:       input.IR.Product.Name,
		SourceIRHash:      input.SourceArtifact.Metadata.Hash,
		Provider:          p.provider.ProviderName(),
		Model:             model,
		TokenCount:        tokens,
		Components:        components,
		TechStack:         input.IR.Implementation,
		BlueprintMarkdown: markdown,
	}

	dependsOn := mergeDependsOn(input.SourceArtifact.ID, input.UpstreamArtifactIDs)

	art, err := ir.NewArtifact(
		"ArchitectureIR",
		"v1.0.0",
		fmt.Sprintf("Processor: %s@%s", p.Name(), p.Version()),
		ir.ArtifactRelations{
			DependsOn:  dependsOn,
			Implements: reqIDs,
		},
		payload,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to build ArchitectureIR artifact: %w", err)
	}

	return &ProcessorOutput{
		Artifact: art,
		Markdown: markdown,
		Handle:   handle,
	}, nil
}

func collectUniqueComponents(engIR *ir.EngineeringIR) []string {
	seen := make(map[string]bool)
	var walk func(nodes []ir.ArchComponentIR)
	walk = func(nodes []ir.ArchComponentIR) {
		for _, n := range nodes {
			seen[n.Name] = true
			walk(n.Children)
		}
	}
	for _, f := range engIR.Features {
		for _, s := range f.Stories {
			walk(s.Architecture)
		}
	}
	list := make([]string, 0, len(seen))
	for name := range seen {
		list = append(list, name)
	}
	sort.Strings(list)
	return list
}

func collectRequirementIDs(engIR *ir.EngineeringIR) []string {
	var ids []string
	for _, f := range engIR.Features {
		for _, s := range f.Stories {
			for _, r := range s.Requirements {
				ids = append(ids, r.ID)
			}
		}
	}
	return ids
}

// DryRunProvider is a deterministic, offline AIProvider that synthesizes an
// architecture blueprint directly from the normalized EngineeringIR JSON.
type DryRunProvider struct{}

// NewDryRunProvider creates a new offline deterministic provider.
func NewDryRunProvider() *DryRunProvider {
	return &DryRunProvider{}
}

func (d *DryRunProvider) ProviderName() string    { return "dry-run" }
func (d *DryRunProvider) AvailableModels() []string { return []string{"fenix-deterministic-v1"} }

func (d *DryRunProvider) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	var engIR ir.EngineeringIR
	if err := json.Unmarshal([]byte(prompt.UserMessage), &engIR); err != nil {
		return contracts.Response{}, fmt.Errorf("dry-run provider expected EngineeringIR JSON: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Architecture Blueprint: %s\n\n", engIR.Product.Name)
	if engIR.Product.Vision != "" {
		fmt.Fprintf(&b, "## Vision\n%s\n\n", engIR.Product.Vision)
	}

	if len(engIR.Product.Constraints) > 0 {
		b.WriteString("## Non-Functional Constraints\n")
		for _, c := range engIR.Product.Constraints {
			if c.Value != "" {
				fmt.Fprintf(&b, "- **%s:** %s\n", c.Name, c.Value)
			} else {
				fmt.Fprintf(&b, "- **%s**\n", c.Name)
			}
		}
		b.WriteString("\n")
	}

	if len(engIR.Implementation) > 0 {
		b.WriteString("## Technology Stack\n")
		groups := make([]string, 0, len(engIR.Implementation))
		for g := range engIR.Implementation {
			groups = append(groups, g)
		}
		sort.Strings(groups)
		for _, g := range groups {
			fmt.Fprintf(&b, "### %s\n", g)
			keys := make([]string, 0, len(engIR.Implementation[g]))
			for k := range engIR.Implementation[g] {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintf(&b, "- %s: %s\n", k, engIR.Implementation[g][k])
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("## Features & Architecture Components\n")
	for _, f := range engIR.Features {
		fmt.Fprintf(&b, "### Feature: %s (`%s`)\n", f.Name, f.ID)
		for _, s := range f.Stories {
			fmt.Fprintf(&b, "- **Story:** %s (`%s`) — %d requirements, %d tests\n",
				s.Name, s.ID, len(s.Requirements), len(s.Tests))
			for _, arch := range s.Architecture {
				writeArchTree(&b, arch, 2)
			}
		}
		b.WriteString("\n")
	}

	text := b.String()
	return contracts.Response{
		Text:         text,
		FinishReason: "stop",
		TokenCount:   len(text) / 4,
		Model:        "fenix-deterministic-v1",
		Metadata:     map[string]interface{}{"mode": "dry-run"},
	}, nil
}

func (d *DryRunProvider) Stream(ctx context.Context, prompt contracts.Prompt) (<-chan string, error) {
	resp, err := d.Chat(ctx, prompt)
	ch := make(chan string, 1)
	if err != nil {
		close(ch)
		return ch, err
	}
	ch <- resp.Text
	close(ch)
	return ch, nil
}

func writeArchTree(b *strings.Builder, node ir.ArchComponentIR, depth int) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(b, "%s- %s\n", indent, node.Name)
	for _, child := range node.Children {
		writeArchTree(b, child, depth+1)
	}
}
