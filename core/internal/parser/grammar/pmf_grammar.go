package grammar

import (
	"fmt"
	"strings"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/lexer"
)

// PMFGrammar implements the Grammar interface for PMF (Processor Manifest Format).
type PMFGrammar struct{}

// NewPMFGrammar creates a new PMF grammar.
func NewPMFGrammar() *PMFGrammar {
	return &PMFGrammar{}
}

// Name returns the name of the grammar.
func (g *PMFGrammar) Name() string {
	return "PMF"
}

// ParseRoot parses the root of a PMF document.
// Supports both "processor_manifest <Name>" and SPEC-105 "processor <Name>".
func (g *PMFGrammar) ParseRoot(ctx *ParserContext) (Node, error) {
	ctx.SkipNewlines()

	if ctx.Check(lexer.TokenError) {
		ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
		return nil, ctx.Errors[0]
	}

	if ctx.CheckKeyword("processor_manifest") || ctx.CheckKeyword("processor") {
		ctx.Advance()
	} else {
		ctx.AddError(fmt.Sprintf("expected 'processor_manifest' or 'processor', got %q", ctx.CurrentToken.Value), ctx.CurrentToken.Span)
		return nil, ctx.Errors[0]
	}

	manifestName, manifestSpan := ctx.ReadWord()
	if manifestName == "" {
		ctx.AddError("expected processor name", manifestSpan)
		return nil, ctx.Errors[len(ctx.Errors)-1]
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	doc := &ProcessorManifestNode{
		Name:     manifestName,
		NodeSpan: manifestSpan,
	}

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
		case ctx.CheckKeyword("version"):
			span := ctx.CurrentToken.Span
			ctx.Advance()
			val, _ := ctx.ReadWord()
			ctx.SkipLine()
			doc.Version = &VersionNode{Value: val, NodeSpan: span}
		case ctx.CheckKeyword("api"):
			ctx.Advance()
			val, _ := ctx.ReadWord()
			ctx.SkipLine()
			doc.APIVersion = val
		case ctx.CheckKeyword("author"):
			span := ctx.CurrentToken.Span
			ctx.Advance()
			val, _ := ctx.ReadLineText()
			ctx.ConsumeEndOfLine()
			doc.Author = &AuthorNode{Name: val, NodeSpan: span}
		case ctx.CheckKeyword("description"):
			span := ctx.CurrentToken.Span
			ctx.Advance()
			inline, _ := ctx.ReadLineText()
			ctx.ConsumeEndOfLine()
			ctx.SkipNewlines()
			var lines []string
			if inline != "" {
				lines = append(lines, inline)
			}
			if ctx.Check(lexer.TokenIndent) {
				lines = append(lines, g.parseListBlock(ctx)...)
			}
			doc.Description = &DescriptionNode{Text: strings.Join(lines, " "), NodeSpan: span}
		case ctx.CheckKeyword("dependencies"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if ctx.Check(lexer.TokenIndent) {
				doc.Dependencies = append(doc.Dependencies, g.parseListBlock(ctx)...)
			}
		case ctx.CheckKeyword("input"):
			doc.Inputs = append(doc.Inputs, g.parseIO(ctx, true))
		case ctx.CheckKeyword("output"):
			doc.Outputs = append(doc.Outputs, g.parseIO(ctx, false))
		case ctx.CheckKeyword("capability"):
			span := ctx.CurrentToken.Span
			ctx.Advance()
			val, _ := ctx.ReadWord()
			ctx.SkipLine()
			doc.Capabilities = append(doc.Capabilities, &CapabilityNode{Name: val, NodeSpan: span})
		case ctx.CheckKeyword("capabilities"):
			span := ctx.CurrentToken.Span
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if ctx.Check(lexer.TokenIndent) {
				for _, item := range g.parseListBlock(ctx) {
					doc.Capabilities = append(doc.Capabilities, &CapabilityNode{Name: item, NodeSpan: span})
				}
			}
		case ctx.CheckKeyword("contracts"):
			doc.Contracts = g.parseContracts(ctx)
		case ctx.CheckKeyword("inference"):
			doc.Inference = g.parseInference(ctx)
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q in PMF manifest %q", ctx.CurrentToken.Value, manifestName), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	return doc, nil
}

// IsKeyword returns true if the identifier is a PMF keyword.
func (g *PMFGrammar) IsKeyword(ident string) bool {
	switch ident {
	case "processor_manifest", "processor", "version", "api", "author", "description",
		"dependencies", "input", "output", "capability", "capabilities",
		"contracts", "consumes", "produces", "guarantees",
		"inference", "profile", "type", "required", "optional":
		return true
	default:
		return false
	}
}

// GetKeywordType returns the token type for a keyword.
func (g *PMFGrammar) GetKeywordType(ident string) lexer.TokenType {
	switch ident {
	case "processor_manifest":
		return lexer.TokenProcessorManifest
	case "processor":
		return lexer.TokenProcessor
	case "version":
		return lexer.TokenVersion
	case "author":
		return lexer.TokenAuthor
	case "description":
		return lexer.TokenDescription
	case "input":
		return lexer.TokenInput
	case "output":
		return lexer.TokenOutput
	case "capability":
		return lexer.TokenCapability
	case "capabilities":
		return lexer.TokenCapabilities
	case "contracts":
		return lexer.TokenContracts
	case "inference":
		return lexer.TokenInference
	default:
		return lexer.TokenIdentifier
	}
}

func (g *PMFGrammar) parseIO(ctx *ParserContext, isInput bool) *InputOutputNode {
	span := ctx.CurrentToken.Span
	ctx.Advance() // consume input/output

	name, _ := ctx.ReadWord()
	io := &InputOutputNode{
		Name:     name,
		IsInput:  isInput,
		NodeSpan: span,
	}

	for !ctx.Check(lexer.TokenNewline) && !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		switch {
		case ctx.CheckKeyword("type"):
			ctx.Advance()
			io.DataType, _ = ctx.ReadWord()
		case ctx.CheckKeyword("required"):
			ctx.Advance()
			io.Required = true
		case ctx.CheckKeyword("optional"):
			ctx.Advance()
			io.Required = false
		default:
			ctx.Advance()
		}
	}
	ctx.ConsumeEndOfLine()
	return io
}

func (g *PMFGrammar) parseContracts(ctx *ParserContext) *ContractsNode {
	span := ctx.CurrentToken.Span
	ctx.Advance() // consume contracts
	ctx.SkipLine()
	ctx.SkipNewlines()

	c := &ContractsNode{NodeSpan: span}
	if !ctx.Match(lexer.TokenIndent) {
		return c
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		switch {
		case ctx.CheckKeyword("consumes"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			c.Consumes = append(c.Consumes, g.parseListBlock(ctx)...)
		case ctx.CheckKeyword("produces"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			c.Produces = append(c.Produces, g.parseListBlock(ctx)...)
		case ctx.CheckKeyword("guarantees"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			c.Guarantees = append(c.Guarantees, g.parseListBlock(ctx)...)
		default:
			ctx.AddError(fmt.Sprintf("unexpected directive %q inside contracts", ctx.CurrentToken.Value), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return c
}

func (g *PMFGrammar) parseInference(ctx *ParserContext) *InferenceNode {
	span := ctx.CurrentToken.Span
	ctx.Advance() // consume inference
	ctx.SkipLine()
	ctx.SkipNewlines()

	inf := &InferenceNode{
		NodeSpan: span,
		Settings: make(map[string]string),
	}
	if !ctx.Match(lexer.TokenIndent) {
		return inf
	}

	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		if ctx.CheckKeyword("profile") {
			ctx.Advance()
			inf.Profile, _ = ctx.ReadWord()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if ctx.Match(lexer.TokenIndent) {
				for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
					ctx.SkipNewlines()
					if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
						break
					}
					k, _ := ctx.ReadWord()
					v, _ := ctx.ReadLineText()
					ctx.ConsumeEndOfLine()
					if k != "" {
						inf.Settings[k] = v
					}
				}
				ctx.Match(lexer.TokenDedent)
			}
		} else {
			k, _ := ctx.ReadWord()
			v, _ := ctx.ReadLineText()
			ctx.ConsumeEndOfLine()
			if k != "" {
				inf.Settings[k] = v
			}
		}
	}

	ctx.Match(lexer.TokenDedent)
	return inf
}

func (g *PMFGrammar) parseListBlock(ctx *ParserContext) []string {
	var items []string
	if !ctx.Match(lexer.TokenIndent) {
		return items
	}
	for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
			break
		}
		line, _ := ctx.ReadLineText()
		ctx.ConsumeEndOfLine()
		line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
		if line != "" {
			items = append(items, line)
		}
	}
	ctx.Match(lexer.TokenDedent)
	return items
}

// Node implementations for PMF

type ProcessorManifestNode struct {
	Name         string
	APIVersion   string
	Version      *VersionNode
	Author       *AuthorNode
	Description  *DescriptionNode
	Dependencies []string
	Inputs       []*InputOutputNode
	Outputs      []*InputOutputNode
	Capabilities []*CapabilityNode
	Contracts    *ContractsNode
	Inference    *InferenceNode
	NodeSpan     lexer.Span
}

func (n *ProcessorManifestNode) Type() NodeType   { return NodeType("ProcessorManifest") }
func (n *ProcessorManifestNode) Span() lexer.Span { return n.NodeSpan }
func (n *ProcessorManifestNode) Children() []Node {
	var children []Node
	if n.Version != nil {
		children = append(children, n.Version)
	}
	if n.Author != nil {
		children = append(children, n.Author)
	}
	if n.Description != nil {
		children = append(children, n.Description)
	}
	for _, io := range n.Inputs {
		children = append(children, io)
	}
	for _, io := range n.Outputs {
		children = append(children, io)
	}
	for _, cap := range n.Capabilities {
		children = append(children, cap)
	}
	if n.Contracts != nil {
		children = append(children, n.Contracts)
	}
	if n.Inference != nil {
		children = append(children, n.Inference)
	}
	return children
}

type VersionNode struct {
	Value    string
	NodeSpan lexer.Span
}

func (n *VersionNode) Type() NodeType   { return NodeType("Version") }
func (n *VersionNode) Span() lexer.Span { return n.NodeSpan }
func (n *VersionNode) Children() []Node { return nil }

type AuthorNode struct {
	Name     string
	NodeSpan lexer.Span
}

func (n *AuthorNode) Type() NodeType   { return NodeType("Author") }
func (n *AuthorNode) Span() lexer.Span { return n.NodeSpan }
func (n *AuthorNode) Children() []Node { return nil }

type DescriptionNode struct {
	Text     string
	NodeSpan lexer.Span
}

func (n *DescriptionNode) Type() NodeType   { return NodeType("Description") }
func (n *DescriptionNode) Span() lexer.Span { return n.NodeSpan }
func (n *DescriptionNode) Children() []Node { return nil }

type InputOutputNode struct {
	Name     string
	DataType string
	Required bool
	IsInput  bool
	NodeSpan lexer.Span
}

func (n *InputOutputNode) Type() NodeType {
	if n.IsInput {
		return NodeType("Input")
	}
	return NodeType("Output")
}
func (n *InputOutputNode) Span() lexer.Span { return n.NodeSpan }
func (n *InputOutputNode) Children() []Node { return nil }

type CapabilityNode struct {
	Name     string
	NodeSpan lexer.Span
}

func (n *CapabilityNode) Type() NodeType   { return NodeType("Capability") }
func (n *CapabilityNode) Span() lexer.Span { return n.NodeSpan }
func (n *CapabilityNode) Children() []Node { return nil }

type ContractsNode struct {
	Consumes   []string
	Produces   []string
	Guarantees []string
	NodeSpan   lexer.Span
}

func (n *ContractsNode) Type() NodeType   { return NodeType("Contracts") }
func (n *ContractsNode) Span() lexer.Span { return n.NodeSpan }
func (n *ContractsNode) Children() []Node { return nil }

type InferenceNode struct {
	Profile  string
	Settings map[string]string
	NodeSpan lexer.Span
}

func (n *InferenceNode) Type() NodeType   { return NodeType("Inference") }
func (n *InferenceNode) Span() lexer.Span { return n.NodeSpan }
func (n *InferenceNode) Children() []Node { return nil }
