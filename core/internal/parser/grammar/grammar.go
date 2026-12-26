package grammar

import (
	"fmt"
	"strings"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/lexer"
)

// Grammar defines the rules for parsing a specific language (FDL, WDL, PMF).
// The Parser Engine is generic and uses a Grammar to understand the syntax.
type Grammar interface {
	// Name returns the name of the grammar (e.g., "FDL", "WDL", "PMF").
	Name() string

	// ParseRoot parses the root of the document.
	ParseRoot(parser *ParserContext) (Node, error)

	// IsKeyword returns true if the given string is a keyword in this grammar.
	IsKeyword(ident string) bool

	// GetKeywordType returns the token type for a keyword.
	GetKeywordType(ident string) lexer.TokenType
}

// ParserContext provides context and token-stream helpers for parsing.
type ParserContext struct {
	Lexer        *lexer.Lexer
	CurrentToken lexer.Token
	PeekToken    lexer.Token
	Errors       []ParseError
}

// ParseError represents a parsing error with source location.
type ParseError struct {
	Message string
	Span    lexer.Span
}

// Error implements the error interface.
func (e ParseError) Error() string {
	if e.Span.Start.Line > 0 {
		return fmt.Sprintf("line %d, col %d: %s", e.Span.Start.Line, e.Span.Start.Column, e.Message)
	}
	return e.Message
}

// Advance moves to the next token in the stream.
func (ctx *ParserContext) Advance() {
	ctx.CurrentToken = ctx.PeekToken
	ctx.PeekToken = ctx.Lexer.NextToken()
}

// Check returns true if the current token has the given type.
func (ctx *ParserContext) Check(tokenType lexer.TokenType) bool {
	return ctx.CurrentToken.Type == tokenType
}

// CheckKeyword returns true if the current token is an identifier or keyword matching kw.
func (ctx *ParserContext) CheckKeyword(kw string) bool {
	return (ctx.CurrentToken.Type.IsKeyword() || ctx.CurrentToken.Type == lexer.TokenIdentifier) &&
		ctx.CurrentToken.Value == kw
}

// Match consumes the current token if it matches tokenType.
func (ctx *ParserContext) Match(tokenType lexer.TokenType) bool {
	if ctx.Check(tokenType) {
		ctx.Advance()
		return true
	}
	return false
}

// SkipNewlines consumes any consecutive NEWLINE tokens.
func (ctx *ParserContext) SkipNewlines() {
	for ctx.Check(lexer.TokenNewline) {
		ctx.Advance()
	}
}

// AddError records a ParseError at the given span.
func (ctx *ParserContext) AddError(message string, span lexer.Span) {
	ctx.Errors = append(ctx.Errors, ParseError{
		Message: message,
		Span:    span,
	})
}

// Expect consumes tokenType or records an error.
func (ctx *ParserContext) Expect(tokenType lexer.TokenType) bool {
	if ctx.Check(tokenType) {
		ctx.Advance()
		return true
	}
	ctx.AddError(fmt.Sprintf("expected %s, got %s (%q)", tokenType, ctx.CurrentToken.Type, ctx.CurrentToken.Value), ctx.CurrentToken.Span)
	return false
}

// ExpectKeyword consumes kw or records an error.
func (ctx *ParserContext) ExpectKeyword(kw string) bool {
	if ctx.CheckKeyword(kw) {
		ctx.Advance()
		return true
	}
	ctx.AddError(fmt.Sprintf("expected keyword %q, got %q", kw, ctx.CurrentToken.Value), ctx.CurrentToken.Span)
	return false
}

// ConsumeEndOfLine consumes a NEWLINE if present.
func (ctx *ParserContext) ConsumeEndOfLine() {
	ctx.Match(lexer.TokenNewline)
}

// ReadWord consumes one or more adjacent tokens (with no whitespace between them)
// to support hyphenated names (max-workers, wait-all), versions (v1.0, 2.1),
// and units (10m, 48h, 2GB, 200ms).
func (ctx *ParserContext) ReadWord() (string, lexer.Span) {
	if ctx.isLineTerminator() {
		return "", ctx.CurrentToken.Span
	}

	startSpan := ctx.CurrentToken.Span
	endSpan := ctx.CurrentToken.Span
	ctx.Advance()

	for !ctx.isLineTerminator() && ctx.CurrentToken.Span.Start.Offset == endSpan.End.Offset {
		endSpan = ctx.CurrentToken.Span
		ctx.Advance()
	}

	span := lexer.Span{Start: startSpan.Start, End: endSpan.End}
	return ctx.Lexer.Slice(span.Start.Offset, span.End.Offset), span
}

// ReadLineText consumes all tokens until NEWLINE, DEDENT, or EOF and returns
// the exact trimmed source slice.
func (ctx *ParserContext) ReadLineText() (string, lexer.Span) {
	if ctx.isLineTerminator() {
		return "", ctx.CurrentToken.Span
	}

	startSpan := ctx.CurrentToken.Span
	endSpan := ctx.CurrentToken.Span
	ctx.Advance()

	for !ctx.isLineTerminator() {
		endSpan = ctx.CurrentToken.Span
		ctx.Advance()
	}

	span := lexer.Span{Start: startSpan.Start, End: endSpan.End}
	text := strings.TrimSpace(ctx.Lexer.Slice(span.Start.Offset, span.End.Offset))
	return text, span
}

// SkipLine consumes the rest of the current line and its trailing newline.
func (ctx *ParserContext) SkipLine() {
	for !ctx.isLineTerminator() {
		ctx.Advance()
	}
	ctx.Match(lexer.TokenNewline)
}

// SkipBlock consumes a balanced INDENT ... DEDENT block if one starts at the current token.
func (ctx *ParserContext) SkipBlock() {
	ctx.SkipNewlines()
	if !ctx.Check(lexer.TokenIndent) {
		return
	}
	depth := 0
	for !ctx.Check(lexer.TokenEOF) {
		if ctx.Check(lexer.TokenIndent) {
			depth++
		} else if ctx.Check(lexer.TokenDedent) {
			depth--
			if depth <= 0 {
				ctx.Advance()
				return
			}
		}
		ctx.Advance()
	}
}

func (ctx *ParserContext) isLineTerminator() bool {
	return ctx.Check(lexer.TokenNewline) ||
		ctx.Check(lexer.TokenIndent) ||
		ctx.Check(lexer.TokenDedent) ||
		ctx.Check(lexer.TokenEOF)
}

// Node represents a node in the parse tree.
type Node interface {
	// Type returns the type of the node.
	Type() NodeType

	// Span returns the span of the node in the source.
	Span() lexer.Span

	// Children returns the child nodes.
	Children() []Node
}

// NodeType represents the type of a parse tree node.
type NodeType string

const (
	NodeTypeDocument       NodeType = "Document"
	NodeTypeProduct        NodeType = "Product"
	NodeTypeVision         NodeType = "Vision"
	NodeTypeUsers          NodeType = "Users"
	NodeTypeConstraints    NodeType = "Constraints"
	NodeTypeFeature        NodeType = "Feature"
	NodeTypeStory          NodeType = "Story"
	NodeTypeRequirement    NodeType = "Requirement"
	NodeTypeAcceptance     NodeType = "Acceptance"
	NodeTypeArchitecture   NodeType = "Architecture"
	NodeTypeTests          NodeType = "Tests"
	NodeTypeImplementation NodeType = "Implementation"
	NodeTypeRelease        NodeType = "Release"
	NodeTypeKeyValue       NodeType = "KeyValue"
	NodeTypeString         NodeType = "String"
	NodeTypeNumber         NodeType = "Number"
	NodeTypeBoolean        NodeType = "Boolean"
	NodeTypeList           NodeType = "List"
	NodeTypeBlock          NodeType = "Block"
)

// ParseRule represents a parsing rule.
type ParseRule func(ctx *ParserContext) (Node, error)
