package parser

import (
	"fmt"
	"strconv"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/lexer"
)

// Severity represents the severity level of a validation diagnostic.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Diagnostic represents a syntax or semantic diagnostic with source location.
type Diagnostic struct {
	Severity Severity
	Message  string
	Span     lexer.Span
}

func (d Diagnostic) String() string {
	if d.Span.Start.Line > 0 {
		return fmt.Sprintf("[%s] line %d, col %d: %s", d.Severity, d.Span.Start.Line, d.Span.Start.Column, d.Message)
	}
	return fmt.Sprintf("[%s] %s", d.Severity, d.Message)
}

// Validate performs semantic validation on a parsed FDL, WDL, or PMF document node.
func Validate(node grammar.Node) []Diagnostic {
	switch doc := node.(type) {
	case *grammar.DocumentNode:
		return validateFDL(doc)
	case *grammar.WorkflowDocumentNode:
		return validateWDL(doc)
	case *grammar.ProcessorManifestNode:
		return validatePMF(doc)
	default:
		return nil
	}
}

func validateFDL(doc *grammar.DocumentNode) []Diagnostic {
	var diags []Diagnostic

	if doc.ProductName == "" {
		diags = append(diags, Diagnostic{
			Severity: SeverityError,
			Message:  "product name cannot be empty",
			Span:     doc.Span(),
		})
	}

	seenFeatures := make(map[string]bool)
	for _, feat := range doc.Features {
		if seenFeatures[feat.Name] {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Message:  fmt.Sprintf("duplicate feature %q", feat.Name),
				Span:     feat.Span(),
			})
		}
		seenFeatures[feat.Name] = true

		if len(feat.Stories) == 0 {
			diags = append(diags, Diagnostic{
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("feature %q has no stories", feat.Name),
				Span:     feat.Span(),
			})
		}

		seenStories := make(map[string]bool)
		for _, story := range feat.Stories {
			if seenStories[story.Name] {
				diags = append(diags, Diagnostic{
					Severity: SeverityError,
					Message:  fmt.Sprintf("duplicate story %q in feature %q", story.Name, feat.Name),
					Span:     story.Span(),
				})
			}
			seenStories[story.Name] = true

			if len(story.Requirements) == 0 {
				diags = append(diags, Diagnostic{
					Severity: SeverityError,
					Message:  fmt.Sprintf("story %q in feature %q must have at least one requirement", story.Name, feat.Name),
					Span:     story.Span(),
				})
			}
		}
	}

	return diags
}

func validateWDL(doc *grammar.WorkflowDocumentNode) []Diagnostic {
	var diags []Diagnostic

	pipelines := make(map[string]*grammar.PipelineNode)
	for _, p := range doc.Pipelines {
		if _, exists := pipelines[p.Name]; exists {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Message:  fmt.Sprintf("duplicate pipeline %q", p.Name),
				Span:     p.Span(),
			})
		}
		pipelines[p.Name] = p
	}

	for _, t := range doc.Triggers {
		if t.PipelineName == "" {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Message:  fmt.Sprintf("trigger %q must specify a target pipeline", t.EventName),
				Span:     t.Span(),
			})
		} else if _, exists := pipelines[t.PipelineName]; !exists {
			diags = append(diags, Diagnostic{
				Severity: SeverityError,
				Message:  fmt.Sprintf("trigger %q references unknown pipeline %q", t.EventName, t.PipelineName),
				Span:     t.Span(),
			})
		}
	}

	for _, p := range doc.Pipelines {
		stages := make(map[string]*grammar.StageNode)
		for _, s := range p.Stages {
			if _, exists := stages[s.Name]; exists {
				diags = append(diags, Diagnostic{
					Severity: SeverityError,
					Message:  fmt.Sprintf("duplicate stage %q in pipeline %q", s.Name, p.Name),
					Span:     s.Span(),
				})
			}
			stages[s.Name] = s

			if s.Processor == nil && s.Fanout == nil {
				diags = append(diags, Diagnostic{
					Severity: SeverityError,
					Message:  fmt.Sprintf("stage %q in pipeline %q must define a processor or fanout", s.Name, p.Name),
					Span:     s.Span(),
				})
			}

			if s.Fanout != nil {
				switch s.Fanout.Strategy {
				case "wait-all", "wait-first", "quorum":
				case "":
					diags = append(diags, Diagnostic{
						Severity: SeverityError,
						Message:  fmt.Sprintf("fanout in stage %q must declare a strategy (wait-all, wait-first, quorum)", s.Name),
						Span:     s.Fanout.Span(),
					})
				default:
					diags = append(diags, Diagnostic{
						Severity: SeverityError,
						Message:  fmt.Sprintf("invalid fanout strategy %q in stage %q", s.Fanout.Strategy, s.Name),
						Span:     s.Fanout.Span(),
					})
				}

				if s.Fanout.Strategy == "quorum" {
					minN, err := strconv.Atoi(s.Fanout.Minimum)
					if err != nil || minN < 1 {
						diags = append(diags, Diagnostic{
							Severity: SeverityError,
							Message:  fmt.Sprintf("quorum fanout in stage %q requires a positive integer 'minimum'", s.Name),
							Span:     s.Fanout.Span(),
						})
					}
				}
			}
		}

		// Validate stage dependencies exist
		for _, s := range p.Stages {
			for _, dep := range s.Dependencies {
				if _, exists := stages[dep]; !exists {
					diags = append(diags, Diagnostic{
						Severity: SeverityError,
						Message:  fmt.Sprintf("stage %q in pipeline %q depends on unknown stage %q", s.Name, p.Name, dep),
						Span:     s.Span(),
					})
				}
			}
		}

		// Detect cycles in stage DAG
		const (
			unvisited = 0
			visiting  = 1
			visited   = 2
		)
		color := make(map[string]int)
		var visit func(name string) bool
		visit = func(name string) bool {
			color[name] = visiting
			stage := stages[name]
			if stage != nil {
				for _, dep := range stage.Dependencies {
					if _, exists := stages[dep]; !exists {
						continue
					}
					if color[dep] == visiting {
						diags = append(diags, Diagnostic{
							Severity: SeverityError,
							Message:  fmt.Sprintf("dependency cycle detected in pipeline %q involving stage %q -> %q", p.Name, name, dep),
							Span:     stage.Span(),
						})
						return true
					}
					if color[dep] == unvisited {
						visit(dep)
					}
				}
			}
			color[name] = visited
			return false
		}

		for _, s := range p.Stages {
			if color[s.Name] == unvisited {
				visit(s.Name)
			}
		}
	}

	return diags
}

func validatePMF(doc *grammar.ProcessorManifestNode) []Diagnostic {
	var diags []Diagnostic
	if doc.Version == nil || doc.Version.Value == "" {
		diags = append(diags, Diagnostic{
			Severity: SeverityWarning,
			Message:  fmt.Sprintf("processor manifest %q does not specify a version", doc.Name),
			Span:     doc.Span(),
		})
	}
	if len(doc.Capabilities) == 0 {
		diags = append(diags, Diagnostic{
			Severity: SeverityWarning,
			Message:  fmt.Sprintf("processor manifest %q does not declare any capabilities", doc.Name),
			Span:     doc.Span(),
		})
	}
	return diags
}
