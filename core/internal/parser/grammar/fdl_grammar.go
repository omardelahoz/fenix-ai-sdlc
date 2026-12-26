package grammar

import (
	"fmt"
	"strings"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/lexer"
)

// FDLGrammar implements the Grammar interface for FDL (Fénix Definition Language).
type FDLGrammar struct{}

// NewFDLGrammar creates a new FDL grammar.
func NewFDLGrammar() *FDLGrammar {
	return &FDLGrammar{}
}

// Name returns the name of the grammar.
func (g *FDLGrammar) Name() string {
	return "FDL"
}

// ParseRoot parses the root of an FDL document.
func (g *FDLGrammar) ParseRoot(ctx *ParserContext) (Node, error) {
	ctx.SkipNewlines()

	if ctx.Check(lexer.TokenError) {
		ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
		return nil, ctx.Errors[0]
	}

	// FDL document starts with "product <name>"
	if !ctx.ExpectKeyword("product") {
		return nil, ctx.Errors[0]
	}

	productName, productSpan := ctx.ReadWord()
	if productName == "" {
		ctx.AddError("expected product name after 'product'", productSpan)
		return nil, ctx.Errors[len(ctx.Errors)-1]
	}
	ctx.SkipLine()

	doc := &DocumentNode{
		ProductName: productName,
		NodeSpan:    productSpan,
	}

	// Parse top-level sections
	for !ctx.Check(lexer.TokenEOF) {
		ctx.SkipNewlines()
		if ctx.Check(lexer.TokenEOF) {
			break
		}

		if ctx.Check(lexer.TokenError) {
			ctx.AddError(ctx.CurrentToken.Value, ctx.CurrentToken.Span)
			ctx.Advance()
			continue
		}

		if ctx.Check(lexer.TokenIndent) {
			ctx.AddError("unexpected indentation at top level", ctx.CurrentToken.Span)
			ctx.SkipBlock()
			continue
		}

		if ctx.Check(lexer.TokenDedent) {
			ctx.Advance()
			continue
		}

		switch {
		case ctx.CheckKeyword("vision"):
			vision, err := g.parseVision(ctx)
			if err != nil {
				return nil, err
			}
			doc.Vision = vision
		case ctx.CheckKeyword("users"):
			users, err := g.parseUsers(ctx)
			if err != nil {
				return nil, err
			}
			doc.Users = users
		case ctx.CheckKeyword("constraints"):
			constraints, err := g.parseConstraints(ctx)
			if err != nil {
				return nil, err
			}
			doc.Constraints = constraints
		case ctx.CheckKeyword("feature"):
			feature, err := g.parseFeature(ctx)
			if err != nil {
				return nil, err
			}
			doc.Features = append(doc.Features, feature)
		case ctx.CheckKeyword("implementation"):
			impl, err := g.parseImplementation(ctx)
			if err != nil {
				return nil, err
			}
			doc.Implementation = impl
		case ctx.CheckKeyword("release"):
			release, err := g.parseRelease(ctx)
			if err != nil {
				return nil, err
			}
			doc.Release = release
		default:
			ctx.AddError(fmt.Sprintf("unexpected top-level directive %q in FDL document", ctx.CurrentToken.Value), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	return doc, nil
}

// IsKeyword returns true if the identifier is an FDL keyword.
func (g *FDLGrammar) IsKeyword(ident string) bool {
	switch ident {
	case "product", "vision", "users", "constraints",
		"feature", "story", "requirement", "acceptance",
		"architecture", "tests", "implementation", "release":
		return true
	default:
		return false
	}
}

// GetKeywordType returns the token type for a keyword.
func (g *FDLGrammar) GetKeywordType(ident string) lexer.TokenType {
	switch ident {
	case "product":
		return lexer.TokenProduct
	case "vision":
		return lexer.TokenVision
	case "users":
		return lexer.TokenUsers
	case "constraints":
		return lexer.TokenConstraints
	case "feature":
		return lexer.TokenFeature
	case "story":
		return lexer.TokenStory
	case "requirement":
		return lexer.TokenRequirement
	case "acceptance":
		return lexer.TokenAcceptance
	case "architecture":
		return lexer.TokenArchitecture
	case "tests":
		return lexer.TokenTests
	case "implementation":
		return lexer.TokenImplementation
	case "release":
		return lexer.TokenRelease
	default:
		return lexer.TokenIdentifier
	}
}

func (g *FDLGrammar) parseVision(ctx *ParserContext) (*VisionNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("vision")
	inlineText, _ := ctx.ReadLineText()
	ctx.ConsumeEndOfLine()
	ctx.SkipNewlines()

	vision := &VisionNode{NodeSpan: span}
	var lines []string
	if inlineText != "" {
		lines = append(lines, inlineText)
	}

	if ctx.Match(lexer.TokenIndent) {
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
			line, _ := ctx.ReadLineText()
			if line != "" {
				lines = append(lines, line)
			}
			ctx.ConsumeEndOfLine()
		}
		ctx.Match(lexer.TokenDedent)
	} else if inlineText == "" {
		ctx.AddError("expected indented block after 'vision'", ctx.CurrentToken.Span)
	}

	vision.Lines = lines
	vision.Text = strings.Join(lines, " ")
	return vision, nil
}

func (g *FDLGrammar) parseUsers(ctx *ParserContext) (*UsersNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("users")
	ctx.SkipLine()
	ctx.SkipNewlines()

	users := &UsersNode{NodeSpan: span}
	if !ctx.Match(lexer.TokenIndent) {
		ctx.AddError("expected indented block after 'users'", ctx.CurrentToken.Span)
		return users, nil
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

		name, itemSpan := ctx.ReadLineText()
		ctx.ConsumeEndOfLine()
		ctx.SkipNewlines()

		entry := UserEntry{
			Name:     name,
			NodeSpan: itemSpan,
		}
		if ctx.Check(lexer.TokenIndent) {
			entry.Descriptions = g.parseIndentedLines(ctx)
		}

		users.UserNames = append(users.UserNames, name)
		users.Users = append(users.Users, entry)
	}

	ctx.Match(lexer.TokenDedent)
	return users, nil
}

func (g *FDLGrammar) parseConstraints(ctx *ParserContext) (*ConstraintsNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("constraints")
	ctx.SkipLine()
	ctx.SkipNewlines()

	constraints := &ConstraintsNode{NodeSpan: span}
	if !ctx.Match(lexer.TokenIndent) {
		ctx.AddError("expected indented block after 'constraints'", ctx.CurrentToken.Span)
		return constraints, nil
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

		line, itemSpan := ctx.ReadLineText()
		ctx.ConsumeEndOfLine()
		ctx.SkipNewlines()

		name, value := splitKeyValue(line)
		item := ConstraintItem{
			Name:     name,
			Value:    value,
			NodeSpan: itemSpan,
		}
		if ctx.Check(lexer.TokenIndent) {
			item.Descriptions = g.parseIndentedLines(ctx)
		}

		constraints.Names = append(constraints.Names, name)
		constraints.Items = append(constraints.Items, item)
	}

	ctx.Match(lexer.TokenDedent)
	return constraints, nil
}

func (g *FDLGrammar) parseFeature(ctx *ParserContext) (*FeatureNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("feature")

	name, nameSpan := ctx.ReadWord()
	if name == "" {
		ctx.AddError("expected feature name after 'feature'", nameSpan)
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	feature := &FeatureNode{
		Name:     name,
		NodeSpan: span,
	}

	if !ctx.Match(lexer.TokenIndent) {
		return feature, nil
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

		if ctx.CheckKeyword("story") {
			story, err := g.parseStory(ctx)
			if err != nil {
				return nil, err
			}
			feature.Stories = append(feature.Stories, story)
		} else {
			ctx.AddError(fmt.Sprintf("expected 'story' inside feature %q, got %q", name, ctx.CurrentToken.Value), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return feature, nil
}

func (g *FDLGrammar) parseStory(ctx *ParserContext) (*StoryNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("story")

	name, nameSpan := ctx.ReadWord()
	if name == "" {
		ctx.AddError("expected story name after 'story'", nameSpan)
	}
	ctx.SkipLine()
	ctx.SkipNewlines()

	story := &StoryNode{
		Name:     name,
		NodeSpan: span,
	}

	if !ctx.Match(lexer.TokenIndent) {
		return story, nil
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
		case ctx.CheckKeyword("requirement"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if ctx.Check(lexer.TokenIndent) {
				story.Requirements = append(story.Requirements, g.parseIndentedLines(ctx)...)
			} else {
				ctx.AddError("expected indented block after 'requirement'", ctx.CurrentToken.Span)
			}
		case ctx.CheckKeyword("acceptance"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if ctx.Check(lexer.TokenIndent) {
				story.Acceptance = append(story.Acceptance, g.parseIndentedLines(ctx)...)
			} else {
				ctx.AddError("expected indented block after 'acceptance'", ctx.CurrentToken.Span)
			}
		case ctx.CheckKeyword("architecture"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if ctx.Check(lexer.TokenIndent) {
				story.Architecture = append(story.Architecture, g.parseArchitectureTree(ctx)...)
			} else {
				ctx.AddError("expected indented block after 'architecture'", ctx.CurrentToken.Span)
			}
		case ctx.CheckKeyword("tests"):
			ctx.Advance()
			ctx.SkipLine()
			ctx.SkipNewlines()
			if ctx.Check(lexer.TokenIndent) {
				for _, line := range g.parseIndentedLines(ctx) {
					kind, desc := splitKeyValue(line)
					if desc == "" {
						story.Tests = append(story.Tests, TestCaseNode{Description: line, Raw: line})
					} else {
						story.Tests = append(story.Tests, TestCaseNode{Kind: kind, Description: desc, Raw: line})
					}
				}
			} else {
				ctx.AddError("expected indented block after 'tests'", ctx.CurrentToken.Span)
			}
		default:
			ctx.AddError(fmt.Sprintf("unexpected section %q inside story %q", ctx.CurrentToken.Value, name), ctx.CurrentToken.Span)
			ctx.SkipLine()
			ctx.SkipBlock()
		}
	}

	ctx.Match(lexer.TokenDedent)
	return story, nil
}

func (g *FDLGrammar) parseArchitectureTree(ctx *ParserContext) []*ArchitectureNode {
	var nodes []*ArchitectureNode
	if !ctx.Match(lexer.TokenIndent) {
		return nodes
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

		label, span := ctx.ReadLineText()
		ctx.ConsumeEndOfLine()
		ctx.SkipNewlines()

		node := &ArchitectureNode{
			Name:     label,
			NodeSpan: span,
		}
		if ctx.Check(lexer.TokenIndent) {
			node.Items = g.parseArchitectureTree(ctx)
		}
		nodes = append(nodes, node)
	}

	ctx.Match(lexer.TokenDedent)
	return nodes
}

func (g *FDLGrammar) parseImplementation(ctx *ParserContext) (*ImplementationNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("implementation")
	ctx.SkipLine()
	ctx.SkipNewlines()

	impl := &ImplementationNode{
		NodeSpan: span,
		Groups:   make(map[string]map[string]string),
		Entries:  make(map[string]string),
	}

	if !ctx.Match(lexer.TokenIndent) {
		ctx.AddError("expected indented block after 'implementation'", ctx.CurrentToken.Span)
		return impl, nil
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

		line, _ := ctx.ReadLineText()
		ctx.ConsumeEndOfLine()
		ctx.SkipNewlines()

		if ctx.Check(lexer.TokenIndent) {
			groupEntries := make(map[string]string)
			for _, subline := range g.parseIndentedLines(ctx) {
				k, v := splitKeyValue(subline)
				groupEntries[k] = v
			}
			impl.Groups[line] = groupEntries
		} else {
			k, v := splitKeyValue(line)
			impl.Entries[k] = v
		}
	}

	ctx.Match(lexer.TokenDedent)
	return impl, nil
}

func (g *FDLGrammar) parseRelease(ctx *ParserContext) (*ReleaseNode, error) {
	span := ctx.CurrentToken.Span
	ctx.ExpectKeyword("release")

	inlineVersion, _ := ctx.ReadWord()
	ctx.SkipLine()
	ctx.SkipNewlines()

	release := &ReleaseNode{
		Version:  inlineVersion,
		NodeSpan: span,
	}

	if inlineVersion != "" {
		release.Versions = append(release.Versions, &ReleaseVersion{
			Version:  inlineVersion,
			NodeSpan: span,
		})
	}

	if !ctx.Match(lexer.TokenIndent) {
		return release, nil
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

		verName, verSpan := ctx.ReadLineText()
		ctx.ConsumeEndOfLine()
		ctx.SkipNewlines()

		rv := &ReleaseVersion{
			Version:  verName,
			NodeSpan: verSpan,
		}

		if ctx.Match(lexer.TokenIndent) {
			for !ctx.Check(lexer.TokenDedent) && !ctx.Check(lexer.TokenEOF) {
				ctx.SkipNewlines()
				if ctx.Check(lexer.TokenDedent) || ctx.Check(lexer.TokenEOF) {
					break
				}
				if ctx.CheckKeyword("scope") {
					ctx.Advance()
					ctx.SkipLine()
					ctx.SkipNewlines()
					if ctx.Check(lexer.TokenIndent) {
						rv.Scope = append(rv.Scope, g.parseIndentedLines(ctx)...)
					}
				} else {
					line, _ := ctx.ReadLineText()
					ctx.ConsumeEndOfLine()
					if line != "" {
						rv.Scope = append(rv.Scope, line)
					}
				}
			}
			ctx.Match(lexer.TokenDedent)
		}

		release.Versions = append(release.Versions, rv)
		if release.Version == "" {
			release.Version = verName
		}
	}

	ctx.Match(lexer.TokenDedent)
	return release, nil
}

func (g *FDLGrammar) parseIndentedLines(ctx *ParserContext) []string {
	var lines []string
	if !ctx.Match(lexer.TokenIndent) {
		return lines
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
		if ctx.Check(lexer.TokenIndent) {
			lines = append(lines, g.parseIndentedLines(ctx)...)
			continue
		}
		line, _ := ctx.ReadLineText()
		ctx.ConsumeEndOfLine()
		if line != "" {
			lines = append(lines, line)
		}
	}

	ctx.Match(lexer.TokenDedent)
	return lines
}

func splitKeyValue(line string) (string, string) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return strings.TrimSpace(line), ""
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:])
}

// Node implementations for FDL

type DocumentNode struct {
	ProductName    string
	Vision         *VisionNode
	Users          *UsersNode
	Constraints    *ConstraintsNode
	Features       []*FeatureNode
	Implementation *ImplementationNode
	Release        *ReleaseNode
	NodeSpan       lexer.Span
}

func (n *DocumentNode) Type() NodeType   { return NodeTypeDocument }
func (n *DocumentNode) Span() lexer.Span { return n.NodeSpan }
func (n *DocumentNode) Children() []Node {
	var children []Node
	if n.Vision != nil {
		children = append(children, n.Vision)
	}
	if n.Users != nil {
		children = append(children, n.Users)
	}
	if n.Constraints != nil {
		children = append(children, n.Constraints)
	}
	for _, f := range n.Features {
		children = append(children, f)
	}
	if n.Implementation != nil {
		children = append(children, n.Implementation)
	}
	if n.Release != nil {
		children = append(children, n.Release)
	}
	return children
}

type VisionNode struct {
	Text     string
	Lines    []string
	NodeSpan lexer.Span
}

func (n *VisionNode) Type() NodeType   { return NodeTypeVision }
func (n *VisionNode) Span() lexer.Span { return n.NodeSpan }
func (n *VisionNode) Children() []Node { return nil }

type UserEntry struct {
	Name         string
	Descriptions []string
	NodeSpan     lexer.Span
}

type UsersNode struct {
	UserNames []string
	Users     []UserEntry
	NodeSpan  lexer.Span
}

func (n *UsersNode) Type() NodeType   { return NodeTypeUsers }
func (n *UsersNode) Span() lexer.Span { return n.NodeSpan }
func (n *UsersNode) Children() []Node { return nil }

type ConstraintItem struct {
	Name         string
	Value        string
	Descriptions []string
	NodeSpan     lexer.Span
}

type ConstraintsNode struct {
	Names    []string
	Items    []ConstraintItem
	NodeSpan lexer.Span
}

func (n *ConstraintsNode) Type() NodeType   { return NodeTypeConstraints }
func (n *ConstraintsNode) Span() lexer.Span { return n.NodeSpan }
func (n *ConstraintsNode) Children() []Node { return nil }

type FeatureNode struct {
	Name     string
	Stories  []*StoryNode
	NodeSpan lexer.Span
}

func (n *FeatureNode) Type() NodeType   { return NodeTypeFeature }
func (n *FeatureNode) Span() lexer.Span { return n.NodeSpan }
func (n *FeatureNode) Children() []Node {
	var children []Node
	for _, s := range n.Stories {
		children = append(children, s)
	}
	return children
}

type ArchitectureNode struct {
	Name     string
	Items    []*ArchitectureNode
	NodeSpan lexer.Span
}

func (n *ArchitectureNode) Type() NodeType   { return NodeTypeArchitecture }
func (n *ArchitectureNode) Span() lexer.Span { return n.NodeSpan }
func (n *ArchitectureNode) Children() []Node {
	var children []Node
	for _, c := range n.Items {
		children = append(children, c)
	}
	return children
}

type TestCaseNode struct {
	Kind        string
	Description string
	Raw         string
}

type StoryNode struct {
	Name         string
	Requirements []string
	Acceptance   []string
	Architecture []*ArchitectureNode
	Tests        []TestCaseNode
	NodeSpan     lexer.Span
}

func (n *StoryNode) Type() NodeType   { return NodeTypeStory }
func (n *StoryNode) Span() lexer.Span { return n.NodeSpan }
func (n *StoryNode) Children() []Node {
	var children []Node
	for _, a := range n.Architecture {
		children = append(children, a)
	}
	return children
}

type ImplementationNode struct {
	Groups   map[string]map[string]string
	Entries  map[string]string
	NodeSpan lexer.Span
}

func (n *ImplementationNode) Type() NodeType   { return NodeTypeImplementation }
func (n *ImplementationNode) Span() lexer.Span { return n.NodeSpan }
func (n *ImplementationNode) Children() []Node { return nil }

type ReleaseVersion struct {
	Version  string
	Scope    []string
	NodeSpan lexer.Span
}

type ReleaseNode struct {
	Version  string
	Versions []*ReleaseVersion
	NodeSpan lexer.Span
}

func (n *ReleaseNode) Type() NodeType   { return NodeTypeRelease }
func (n *ReleaseNode) Span() lexer.Span { return n.NodeSpan }
func (n *ReleaseNode) Children() []Node { return nil }
