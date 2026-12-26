package grammar

import (
	"fmt"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/lexer"
)

// WDLGrammar implements the Grammar interface for WDL (Workflow Definition Language).
type WDLGrammar struct{}

// NewWDLGrammar creates a new WDL grammar.
func NewWDLGrammar() *WDLGrammar {
	return &WDLGrammar{}
}

// Name returns the name of the grammar.
func (g *WDLGrammar) Name() string {
	return "WDL"
}

// ParseRoot parses the root of a WDL document.
func (g *WDLGrammar) ParseRoot(ctx *ParserContext) (Node, error) {
	ctx.SkipNewlines()

	if ctx.Check(lexer.TokenError) {
		ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
		return nil, ctx.Errors[0]
	}

	// WDL document starts with "workflow <name>"
	if !ctx.ExpectKeyword("workflow") {
		return nil, ctx.Errors[0]
	}

	workflowName, workflowSpan := ctx.ReadWord()
	if workflowName == "" {
		ctx.AddError("expected workflow name after 'workflow'", workflowSpan)
		return nil, ctx.Errors[len(ctx.Errors)-1]
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	doc := &WorkflowDocumentNode{
		WorkflowName: workflowName,
		NodeSpan:     workflowSpan,
	}

	// Support both flat top-level declarations (SPEC-104) and indented-under-workflow style.
	indentedBody := ctx.Match(lexer.TokenIndent)

	for !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenEOF) {
			break
		}
		if indentedBody && ctx.Check(lexer.TokenDedent) {
			ctx.Advance()
			break
		}
		if ctx.Check(lexer.TokenError) {
			ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
			ctx.Advance()
			continue
		}

		switch {
		case ctx.CheckKeyword("on"):
			trigger, err := g.parseTrigger(ctx)
			if err != nil {
				return nil, err
			}
			doc.Triggers = append(doc.Triggers, trigger)
		case ctx.CheckKeyword("pipeline"):
			pipeline, err := g.parsePipeline(ctx)
			if err != nil {
				return nil, err
			}
			doc.Pipelines = append(doc.Pipelines, pipeline)
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q in WDL workflow %q", ctx.CurrentToken.Value, workflowName), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	return doc, nil
}

// IsKeyword returns true if the identifier is a WDL keyword.
func (g *WDLGrammar) IsKeyword(ident string) bool {
	switch ident {
	case "workflow", "on", "pipeline", "stage", "processor", "processors",
		"policy", "depends", "fanout", "strategy", "minimum", "gate",
		"timeout", "approvers", "retry", "attempts", "backoff",
		"resources", "max-workers", "memory", "priority":
		return true
	default:
		return false
	}
}

// GetKeywordType returns the token type for a keyword.
func (g *WDLGrammar) GetKeywordType(ident string) lexer.TokenType {
	switch ident {
	case "workflow":
		return lexer.TokenWorkflow
	case "on":
		return lexer.TokenOn
	case "pipeline":
		return lexer.TokenPipeline
	case "stage":
		return lexer.TokenStage
	case "processor":
		return lexer.TokenProcessor
	case "processors":
		return lexer.TokenProcessors
	case "policy":
		return lexer.TokenPolicy
	case "depends":
		return lexer.TokenDepends
	case "fanout":
		return lexer.TokenFanout
	case "strategy":
		return lexer.TokenStrategy
	case "minimum":
		return lexer.TokenMinimum
	case "gate":
		return lexer.TokenGate
	case "timeout":
		return lexer.TokenTimeout
	case "approvers":
		return lexer.TokenApprovers
	default:
		return lexer.TokenIdentifier
	}
}

func (g *WDLGrammar) parseTrigger(ctx *ParserContext) (*TriggerNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("on")

	eventName, eventSpan := ctx.ReadWord()
	if eventName == "" {
		ctx.AddError("expected event name after 'on'", eventSpan)
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	trigger := &TriggerNode{
		EventName: eventName,
		NodeSpan:  span,
	}

	if ctx.Match(lexer.TokenIndent) {
		for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
			ctx.SkipNewlines()
			if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
				break
			}
			if ctx.CheckKeyword("pipeline") {
				ctx.Advance()
				pipelineName, pSpan := ctx.ReadWord()
				if pipelineName == "" {
					ctx.AddError("expected pipeline name in trigger", pSpan)
				}
				trigger.PipelineName = pipelineName
				ctx.SkipLine()
			} else {
				ctx.AddError(fmt.Sprintf("unexpected directive %q inside 'on %s'", ctx.CurrentToken.Value, eventName), ctx.CurrentToken.Span)
				ctx.SkipLine()
				ctx.SkipBlock()
			}
		}
		ctx.Match(lexer.TokenDedent)
	}

	return trigger, nil
}

func (g *WDLGrammar) parsePipeline(ctx *ParserContext) (*PipelineNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("pipeline")

	name, nameSpan := ctx.ReadWord()
	if name == "" {
		ctx.AddError("expected pipeline name after 'pipeline'", nameSpan)
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	pipeline := &PipelineNode{
		Name:     name,
		NodeSpan: span,
	}

	// Support both indented stages under pipeline and top-level stages following pipeline.
	indentedStages := ctx.Match(lexer.TokenIndent)

	for !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenEOF) {
			break
		}
		if indentedStages && ctx.Check(lexer.TokenDedent) {
			ctx.Advance()
			break
		}
		if !indentedStages && (ctx.Check(lexer.TokenDedent) || ctx.CheckKeyword("pipeline") || ctx.CheckKeyword("on")) {
			break
		}
		if ctx.CheckKeyword("stage") {
			stage, err := g.parseStage(ctx)
			if err != nil {
				return nil, err
			}
			pipeline.Stages = append(pipeline.Stages, stage)
		} else {
			if !indentedStages {
				break
			}
			ctx.AddError(fmt.Sprintf("expected 'stage' inside pipeline %q, got %q", name, ctx.CurrentToken.Value), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	return pipeline, nil
}

func (g *WDLGrammar) parseStage(ctx *ParserContext) (*StageNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("stage")

	name, nameSpan := ctx.ReadWord()
	if name == "" {
		ctx.AddError("expected stage name after 'stage'", nameSpan)
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	stage := &StageNode{
		Name:     name,
		NodeSpan: span,
	}

	if !ctx.Match(lexer.TokenIndent) {
		return stage, nil
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		if ctx.Check(lexer.TokenError) {
			ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
			ctx.Advance()
			continue
		}

		switch {
		case ctx.CheckKeyword("depends"):
			ctx.Advance()
			for !ctx.Check(lexer.TokenNewline) && !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
				dep, _ := ctx.ReadWord()
				if dep != "" {
					stage.Dependencies = append(stage.Dependencies, dep)
				}
				ctx.Match(lexer.TokenComma)
			}
			ctx.ConsumeEndOfLine()
			ctx.SkipNewlines()
			if ctx.Match(lexer.TokenIndent) {
				for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
					ctx.SkipNewlines()
					if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
						break
					}
					dep, _ := ctx.ReadWord()
					if dep != "" {
						stage.Dependencies = append(stage.Dependencies, dep)
					}
					ctx.SkipLine()
				}
				ctx.Match(lexer.TokenDedent)
			}
		case ctx.CheckKeyword("processor"):
			processor, err := g.parseProcessor(ctx)
			if err != nil {
				return nil, err
			}
			stage.Processor = processor
		case ctx.CheckKeyword("fanout"):
			fanout, err := g.parseFanout(ctx)
			if err != nil {
				return nil, err
			}
			stage.Fanout = fanout
		case ctx.CheckKeyword("gate"):
			gate, err := g.parseGate(ctx)
			if err != nil {
				return nil, err
			}
			stage.Gate = gate
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q inside stage %q", ctx.CurrentToken.Value, name), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return stage, nil
}

func (g *WDLGrammar) parseProcessor(ctx *ParserContext) (*ProcessorNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("processor")

	name, nameSpan := ctx.ReadWord()
	if name == "" {
		ctx.AddError("expected processor name after 'processor'", nameSpan)
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	return g.parseProcessorBody(ctx, name, span)
}

func (g *WDLGrammar) parseProcessorBody(ctx *ParserContext, name string, span lexer.Span) (*ProcessorNode, error) {
	processor := &ProcessorNode{
		Name:     name,
		NodeSpan: span,
	}

	if !ctx.Match(lexer.TokenIndent) {
		return processor, nil
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		if ctx.Check(lexer.TokenError) {
			ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
			ctx.Advance()
			continue
		}

		switch {
		case ctx.CheckKeyword("policy"):
			policy, err := g.parsePolicy(ctx)
			if err != nil {
				return nil, err
			}
			if processor.Policy == nil {
				processor.Policy = policy
			} else {
				if policy.Retry != nil {
					processor.Policy.Retry = policy.Retry
				}
				if policy.Resources != nil {
					processor.Policy.Resources = policy.Resources
				}
			}
		case ctx.CheckKeyword("resources"):
			resources, err := g.parseResources(ctx)
			if err != nil {
				return nil, err
			}
			if processor.Policy == nil {
				processor.Policy = &PolicyNode{NodeSpan: resources.NodeSpan}
			}
			processor.Policy.Resources = resources
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q inside processor %q", ctx.CurrentToken.Value, name), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return processor, nil
}

func (g *WDLGrammar) parsePolicy(ctx *ParserContext) (*PolicyNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("policy")
	ctx.SkipLine()
	ctx.SkipNewlines()

	policy := &PolicyNode{NodeSpan: span}
	if !ctx.Match(lexer.TokenIndent) {
		return policy, nil
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		if ctx.Check(lexer.TokenError) {
			ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
			ctx.Advance()
			continue
		}

		switch {
		case ctx.CheckKeyword("retry"):
			retry, err := g.parseRetryPolicy(ctx)
			if err != nil {
				return nil, err
			}
			policy.Retry = retry
		case ctx.CheckKeyword("resources"):
			resources, err := g.parseResources(ctx)
			if err != nil {
				return nil, err
			}
			policy.Resources = resources
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q inside policy", ctx.CurrentToken.Value), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return policy, nil
}

func (g *WDLGrammar) parseRetryPolicy(ctx *ParserContext) (*RetryPolicyNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("retry")
	ctx.SkipLine()
	ctx.SkipNewlines()

	retry := &RetryPolicyNode{NodeSpan: span}
	if !ctx.Match(lexer.TokenIndent) {
		return retry, nil
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		paramName, pSpan := ctx.ReadWord()
		paramValue, _ := ctx.ReadWord()
		ctx.SkipLine()

		switch paramName {
		case "attempts":
			retry.Attempts = paramValue
		case "backoff":
			retry.Backoff = paramValue
		case "timeout":
			retry.Timeout = paramValue
		default:
			ctx.AddError(fmt.Sprintf("unknown retry parameter %q", paramName), pSpan)
		}
	}

	ctx.Match(lexer.TokenDedent)
	return retry, nil
}

func (g *WDLGrammar) parseResources(ctx *ParserContext) (*ResourcesNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("resources")
	ctx.SkipLine()
	ctx.SkipNewlines()

	resources := &ResourcesNode{NodeSpan: span}
	if !ctx.Match(lexer.TokenIndent) {
		return resources, nil
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		paramName, pSpan := ctx.ReadWord()
		paramValue, _ := ctx.ReadWord()
		ctx.SkipLine()

		switch paramName {
		case "max-workers":
			resources.MaxWorkers = paramValue
		case "memory":
			resources.Memory = paramValue
		case "priority":
			resources.Priority = paramValue
		default:
			ctx.AddError(fmt.Sprintf("unknown resource parameter %q", paramName), pSpan)
		}
	}

	ctx.Match(lexer.TokenDedent)
	return resources, nil
}

func (g *WDLGrammar) parseFanout(ctx *ParserContext) (*FanoutNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("fanout")
	ctx.SkipLine()
	ctx.SkipNewlines()

	fanout := &FanoutNode{NodeSpan: span}
	if !ctx.Match(lexer.TokenIndent) {
		ctx.AddError("expected indented block after 'fanout'", ctx.CurrentToken.Span)
		return fanout, nil
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		if ctx.Check(lexer.TokenError) {
			ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
			ctx.Advance()
			continue
		}

		switch {
		case ctx.CheckKeyword("strategy"):
			ctx.Advance()
			strategy, sSpan := ctx.ReadWord()
			if strategy == "" {
				ctx.AddError("expected strategy value after 'strategy'", sSpan)
			}
			fanout.Strategy = strategy
			ctx.SkipLine()
		case ctx.CheckKeyword("minimum"):
			ctx.Advance()
			minVal, mSpan := ctx.ReadWord()
			if minVal == "" {
				ctx.AddError("expected minimum value after 'minimum'", mSpan)
			}
			fanout.Minimum = minVal
			ctx.SkipLine()
		case ctx.CheckKeyword("processors"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if !ctx.Match(lexer.TokenIndent) {
				ctx.AddError("expected indented block after 'processors'", ctx.CurrentToken.Span)
				continue
			}
			for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
				ctx.SkipNewlines()
				if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
					break
				}
				pName, pSpan := ctx.ReadWord()
				ctx.SkipLine()
				ctx.SkipNewlines()
				proc, err := g.parseProcessorBody(ctx, pName, pSpan)
				if err != nil {
					return nil, err
				}
				fanout.Processors = append(fanout.Processors, proc)
			}
			ctx.Match(lexer.TokenDedent)
		case ctx.CheckKeyword("processor"):
			proc, err := g.parseProcessor(ctx)
			if err != nil {
				return nil, err
			}
			fanout.Processors = append(fanout.Processors, proc)
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q inside fanout", ctx.CurrentToken.Value), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return fanout, nil
}

func (g *WDLGrammar) parseGate(ctx *ParserContext) (*GateNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("gate")

	gateName, _ := ctx.ReadWord()
	ctx.SkipLine()
	ctx.SkipNewlines()

	gate := &GateNode{
		Name:     gateName,
		NodeSpan: span,
	}

	if !ctx.Match(lexer.TokenIndent) {
		return gate, nil
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		if ctx.Check(lexer.TokenError) {
			ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
			ctx.Advance()
			continue
		}

		switch {
		case ctx.CheckKeyword("timeout"):
			ctx.Advance()
			timeout, _ := ctx.ReadWord()
			gate.Timeout = timeout
			ctx.SkipLine()
		case ctx.CheckKeyword("approvers"):
			ctx.Advance()
			for !ctx.Check(lexer.TokenNewline) && !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
				approver, _ := ctx.ReadWord()
				if approver != "" {
					gate.Approvers = append(gate.Approvers, approver)
				}
				ctx.Match(lexer.TokenComma)
			}
			ctx.ConsumeEndOfLine()
			ctx.SkipNewlines()
			if ctx.Match(lexer.TokenIndent) {
				for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
					ctx.SkipNewlines()
					if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
						break
					}
					approver, _ := ctx.ReadLineText()
					ctx.ConsumeEndOfLine()
					if approver != "" {
						gate.Approvers = append(gate.Approvers, approver)
					}
				}
				ctx.Match(lexer.TokenDedent)
			}
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q inside gate %q", ctx.CurrentToken.Value, gateName), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return gate, nil
}

// Node implementations for WDL

type WorkflowDocumentNode struct {
	WorkflowName string
	Triggers     []*TriggerNode
	Pipelines    []*PipelineNode
	NodeSpan     lexer.Span
}

func (n *WorkflowDocumentNode) Type() NodeType   { return NodeTypeDocument }
func (n *WorkflowDocumentNode) Span() lexer.Span { return n.NodeSpan }
func (n *WorkflowDocumentNode) Children() []Node {
	var children []Node
	for _, t := range n.Triggers {
		children = append(children, t)
	}
	for _, p := range n.Pipelines {
		children = append(children, p)
	}
	return children
}

type TriggerNode struct {
	EventName    string
	PipelineName string
	NodeSpan     lexer.Span
}

func (n *TriggerNode) Type() NodeType   { return NodeType("Trigger") }
func (n *TriggerNode) Span() lexer.Span { return n.NodeSpan }
func (n *TriggerNode) Children() []Node { return nil }

type PipelineNode struct {
	Name     string
	Stages   []*StageNode
	NodeSpan lexer.Span
}

func (n *PipelineNode) Type() NodeType   { return NodeType("Pipeline") }
func (n *PipelineNode) Span() lexer.Span { return n.NodeSpan }
func (n *PipelineNode) Children() []Node {
	var children []Node
	for _, s := range n.Stages {
		children = append(children, s)
	}
	return children
}

type StageNode struct {
	Name         string
	Processor    *ProcessorNode
	Dependencies []string
	Fanout       *FanoutNode
	Gate         *GateNode
	NodeSpan     lexer.Span
}

func (n *StageNode) Type() NodeType   { return NodeType("Stage") }
func (n *StageNode) Span() lexer.Span { return n.NodeSpan }
func (n *StageNode) Children() []Node {
	var children []Node
	if n.Processor != nil {
		children = append(children, n.Processor)
	}
	if n.Fanout != nil {
		children = append(children, n.Fanout)
	}
	if n.Gate != nil {
		children = append(children, n.Gate)
	}
	return children
}

type ProcessorNode struct {
	Name     string
	Policy   *PolicyNode
	NodeSpan lexer.Span
}

func (n *ProcessorNode) Type() NodeType   { return NodeType("Processor") }
func (n *ProcessorNode) Span() lexer.Span { return n.NodeSpan }
func (n *ProcessorNode) Children() []Node {
	if n.Policy != nil {
		return []Node{n.Policy}
	}
	return nil
}

type PolicyNode struct {
	Retry     *RetryPolicyNode
	Resources *ResourcesNode
	NodeSpan  lexer.Span
}

func (n *PolicyNode) Type() NodeType   { return NodeType("Policy") }
func (n *PolicyNode) Span() lexer.Span { return n.NodeSpan }
func (n *PolicyNode) Children() []Node {
	var children []Node
	if n.Retry != nil {
		children = append(children, n.Retry)
	}
	if n.Resources != nil {
		children = append(children, n.Resources)
	}
	return children
}

type RetryPolicyNode struct {
	Attempts string
	Backoff  string
	Timeout  string
	NodeSpan lexer.Span
}

func (n *RetryPolicyNode) Type() NodeType   { return NodeType("RetryPolicy") }
func (n *RetryPolicyNode) Span() lexer.Span { return n.NodeSpan }
func (n *RetryPolicyNode) Children() []Node { return nil }

type ResourcesNode struct {
	MaxWorkers string
	Memory     string
	Priority   string
	NodeSpan   lexer.Span
}

func (n *ResourcesNode) Type() NodeType   { return NodeType("Resources") }
func (n *ResourcesNode) Span() lexer.Span { return n.NodeSpan }
func (n *ResourcesNode) Children() []Node { return nil }

type FanoutNode struct {
	Strategy   string
	Minimum    string
	Processors []*ProcessorNode
	NodeSpan   lexer.Span
}

func (n *FanoutNode) Type() NodeType   { return NodeType("Fanout") }
func (n *FanoutNode) Span() lexer.Span { return n.NodeSpan }
func (n *FanoutNode) Children() []Node {
	var children []Node
	for _, p := range n.Processors {
		children = append(children, p)
	}
	return children
}

type GateNode struct {
	Name      string
	Timeout   string
	Approvers []string
	NodeSpan  lexer.Span
}

func (n *GateNode) Type() NodeType   { return NodeType("Gate") }
func (n *GateNode) Span() lexer.Span { return n.NodeSpan }
func (n *GateNode) Children() []Node { return nil }
