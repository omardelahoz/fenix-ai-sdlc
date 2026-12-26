package runtime

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
)

var pkgCounter atomic.Uint64

// ProcessorRegistry maps WDL processor names to concrete Processor implementations (SPEC-103).
type ProcessorRegistry struct {
	mu         sync.RWMutex
	processors map[string]Processor
	fallback   func(name string) Processor
}

// NewProcessorRegistry creates a registry with default core processors and a generic fallback.
func NewProcessorRegistry(k *kernel.FenixKernel, provider contracts.AIProvider) *ProcessorRegistry {
	if provider == nil {
		provider = NewDryRunProvider()
	}

	reg := &ProcessorRegistry{
		processors: make(map[string]Processor),
		fallback: func(name string) Processor {
			return NewGenericProcessor(name, k, provider)
		},
	}

	reg.Register("DiscoveryProcessor", NewDiscoveryProcessor(k, provider))
	reg.Register("RequirementsProcessor", NewRequirementsProcessor(k, provider))
	reg.Register("ArchitectureProcessor", NewArchitectureProcessor(k, provider))
	reg.Register("DevelopmentProcessor", NewDevelopmentProcessor(k, provider))
	return reg
}

// Register binds a processor name to an implementation.
func (r *ProcessorRegistry) Register(name string, proc Processor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.processors[name] = proc
}

// Resolve returns a registered processor or creates one via the fallback factory.
func (r *ProcessorRegistry) Resolve(name string) (Processor, error) {
	r.mu.RLock()
	proc, exists := r.processors[name]
	fb := r.fallback
	r.mu.RUnlock()

	if exists {
		return proc, nil
	}
	if fb != nil {
		return fb(name), nil
	}
	return nil, fmt.Errorf("processor %q is not registered", name)
}

// GenericProcessorPayload is the payload produced by a GenericProcessor stage execution.
type GenericProcessorPayload struct {
	ProcessorName string `json:"processor_name"`
	ProductName   string `json:"product_name"`
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	TokenCount    int    `json:"token_count"`
	Output        string `json:"output"`
}

// GenericProcessor executes any WDL-declared processor through the Fénix Kernel + AIProvider.
type GenericProcessor struct {
	name     string
	kernel   *kernel.FenixKernel
	provider contracts.AIProvider
}

// NewGenericProcessor creates a generic processor bound to a Kernel and AIProvider.
func NewGenericProcessor(name string, k *kernel.FenixKernel, provider contracts.AIProvider) *GenericProcessor {
	if provider == nil {
		provider = NewDryRunProvider()
	}
	return &GenericProcessor{
		name:     name,
		kernel:   k,
		provider: provider,
	}
}

func (p *GenericProcessor) Name() string    { return p.name }
func (p *GenericProcessor) Version() string { return "1.0.0" }

func (p *GenericProcessor) Process(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
	var normalizedIR, productName, sourceID, sourceHash string
	if input.IR != nil {
		var err error
		normalizedIR, err = input.IR.NormalizedJSON()
		if err != nil {
			return nil, fmt.Errorf("failed to serialize EngineeringIR: %w", err)
		}
		productName = input.IR.Product.Name
	} else {
		normalizedIR = fmt.Sprintf(`{"schema_version":"1.0","product":{"id":"prod:workflow","name":"%s"}}`, p.name)
		productName = "WorkflowContext"
	}
	if input.SourceArtifact != nil {
		sourceID = input.SourceArtifact.ID
		sourceHash = input.SourceArtifact.Metadata.Hash
	}

	prompt := contracts.Prompt{
		SystemMessage: composeSystemPrompt(input.AgentPrompt, fmt.Sprintf("You are the Fénix %s. Analyze the normalized EngineeringIR JSON and produce a concise, structured engineering output for your stage.", p.name)),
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

	seq := pkgCounter.Add(1)
	pkg := &contracts.ExecutionPackage{
		Metadata: contracts.PackageMetadata{
			ID:            fmt.Sprintf("pkg-%s-%d", p.name, seq),
			Version:       "v1",
			SchemaVersion: "1.0",
			KernelVersion: "0.1.0",
			TraceID:       fmt.Sprintf("trace-%d-%d", time.Now().UnixNano(), seq),
			CorrelationID: sourceID,
		},
		Task: contracts.TaskDescriptor{
			ID:   fmt.Sprintf("task-%s-%d", p.name, seq),
			Type: p.name,
		},
		Executor: contracts.ExecutorDescriptor{
			ID:           p.name,
			Type:         "Processor",
			Version:      p.Version(),
			Capabilities: []string{"reasoning"},
		},
		Snapshot: contracts.ExecutionSnapshot{
			MemoryReferences: []string{sourceID, sourceHash},
		},
		Policies: contracts.ExecutionPolicies{
			MaxTokens: 16000,
			RetryPolicy: contracts.RetryConfig{
				MaxRetries:      1,
				BackoffStrategy: "exponential",
			},
		},
		Resources: contracts.ResourceAllocation{
			Provider:        p.provider.ProviderName(),
			EstimatedTokens: len(normalizedIR) / 4,
			ReservedTokens:  4096,
			Priority:        1,
			Deadline:        time.Now().Add(5 * time.Minute),
		},
		Contracts: contracts.Contracts{
			ExpectedFormat: "markdown",
		},
	}

	handle, err := p.kernel.ExecuteWith(ctx, pkg, exec)
	if err != nil {
		return nil, fmt.Errorf("processor %s failed: %w", p.name, err)
	}

	var output, model string
	var tokens int
	if handle.Result != nil {
		output = handle.Result.Output
		model = handle.Result.Model
		tokens = handle.Result.TokenCount
	}

	deps := []string{}
	if sourceID != "" {
		deps = append(deps, sourceID)
	}

	payload := GenericProcessorPayload{
		ProcessorName: p.name,
		ProductName:   productName,
		Provider:      p.provider.ProviderName(),
		Model:         model,
		TokenCount:    tokens,
		Output:        output,
	}

	art, err := ir.NewArtifact(
		p.name+"IR",
		"v1.0.0",
		fmt.Sprintf("Processor: %s@%s", p.name, p.Version()),
		ir.ArtifactRelations{DependsOn: deps},
		payload,
	)
	if err != nil {
		return nil, err
	}

	return &ProcessorOutput{
		Artifact: art,
		Markdown: output,
		Handle:   handle,
	}, nil
}
