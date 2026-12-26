package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	internalParser "github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
)

// Language identifies one of the Fénix DSLs.
type Language string

const (
	LangFDL Language = "FDL"
	LangWDL Language = "WDL"
	LangPMF Language = "PMF"
)

// Diagnostic is a syntax or semantic diagnostic returned by validation.
type Diagnostic = internalParser.Diagnostic

// Severity represents a diagnostic severity level.
type Severity = internalParser.Severity

const (
	SeverityError   = internalParser.SeverityError
	SeverityWarning = internalParser.SeverityWarning
)

// ValidationResult contains the outcome of parsing and validating a DSL document.
type ValidationResult struct {
	FilePath    string
	Language    Language
	Summary     string
	Node        grammar.Node
	Diagnostics []Diagnostic
}

// HasErrors returns true if the result contains at least one error-level diagnostic.
func (r *ValidationResult) HasErrors() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// DetectLanguage infers the DSL language from a file extension.
func DetectLanguage(filePath string) (Language, error) {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".fdl":
		return LangFDL, nil
	case ".wdl":
		return LangWDL, nil
	case ".pmf":
		return LangPMF, nil
	default:
		return "", fmt.Errorf("unsupported file extension %q (expected .fdl, .wdl, or .pmf)", filepath.Ext(filePath))
	}
}

// ValidateFile reads, parses, and semantically validates a .fdl, .wdl, or .pmf file.
func ValidateFile(filePath string) (*ValidationResult, error) {
	lang, err := DetectLanguage(filePath)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", filePath, err)
	}

	return ValidateSource(lang, string(data), filePath), nil
}

// ValidateSource parses and semantically validates DSL source text.
func ValidateSource(lang Language, source, fileName string) *ValidationResult {
	res := &ValidationResult{
		FilePath: fileName,
		Language: lang,
	}

	var g grammar.Grammar
	switch lang {
	case LangFDL:
		g = grammar.NewFDLGrammar()
	case LangWDL:
		g = grammar.NewWDLGrammar()
	case LangPMF:
		g = grammar.NewPMFGrammar()
	default:
		res.Diagnostics = append(res.Diagnostics, Diagnostic{
			Severity: SeverityError,
			Message:  fmt.Sprintf("unknown language %q", lang),
		})
		return res
	}

	p := internalParser.NewParser(g, source, fileName)
	node, err := p.Parse()
	res.Node = node

	if err != nil {
		if pe, ok := err.(*internalParser.ParseError); ok {
			for _, sub := range pe.Errors {
				res.Diagnostics = append(res.Diagnostics, Diagnostic{
					Severity: SeverityError,
					Message:  sub.Message,
					Span:     sub.Span,
				})
			}
		} else if ge, ok := err.(grammar.ParseError); ok {
			res.Diagnostics = append(res.Diagnostics, Diagnostic{
				Severity: SeverityError,
				Message:  ge.Message,
				Span:     ge.Span,
			})
		} else {
			res.Diagnostics = append(res.Diagnostics, Diagnostic{
				Severity: SeverityError,
				Message:  err.Error(),
			})
		}
	}

	if node != nil {
		res.Summary = summarizeNode(node)
		res.Diagnostics = append(res.Diagnostics, internalParser.Validate(node)...)
	}

	return res
}

func summarizeNode(node grammar.Node) string {
	switch doc := node.(type) {
	case *grammar.DocumentNode:
		storyCount := 0
		for _, f := range doc.Features {
			storyCount += len(f.Stories)
		}
		userCount := 0
		if doc.Users != nil {
			userCount = len(doc.Users.Users)
		}
		constraintCount := 0
		if doc.Constraints != nil {
			constraintCount = len(doc.Constraints.Items)
		}
		return fmt.Sprintf("product %q (%d features, %d stories, %d users, %d constraints)",
			doc.ProductName, len(doc.Features), storyCount, userCount, constraintCount)
	case *grammar.WorkflowDocumentNode:
		stageCount := 0
		for _, p := range doc.Pipelines {
			stageCount += len(p.Stages)
		}
		return fmt.Sprintf("workflow %q (%d triggers, %d pipelines, %d stages)",
			doc.WorkflowName, len(doc.Triggers), len(doc.Pipelines), stageCount)
	case *grammar.ProcessorManifestNode:
		ver := "unspecified"
		if doc.Version != nil && doc.Version.Value != "" {
			ver = doc.Version.Value
		}
		return fmt.Sprintf("processor %q (version %s, %d capabilities)",
			doc.Name, ver, len(doc.Capabilities))
	default:
		return string(node.Type())
	}
}
