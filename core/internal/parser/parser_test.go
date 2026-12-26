package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/lexer"
)

// ExampleParser_Parse demonstrates how to parse an FDL document.
func ExampleParser_Parse() {
	source := `
product BookingSystem

vision
    A modern booking system for healthcare appointments.

users
    Patient
    Doctor
    Administrator

constraints
    MaxLatency: 100ms
    OfflineSupport

feature AppointmentBooking
    story BookAppointment
        requirement
            Patient can book appointments
`

	// Create parser with FDL grammar
	fdlGrammar := grammar.NewFDLGrammar()
	parser := NewParser(fdlGrammar, source, "example.fdl")

	// Parse
	doc, err := parser.Parse()
	if err != nil {
		fmt.Printf("Parse error: %v\n", err)
		return
	}

	// Access parsed document
	if docNode, ok := doc.(*grammar.DocumentNode); ok {
		fmt.Printf("Product: %s\n", docNode.ProductName)
		if docNode.Vision != nil {
			fmt.Printf("Vision: %s\n", docNode.Vision.Text)
		}
		fmt.Printf("Features: %d\n", len(docNode.Features))
	}
}

func TestLexer(t *testing.T) {
	source := `product BookingSystem`

	lex := lexer.NewLexer(source, "test.fdl")
	tokens := lex.Tokenize()

	if len(tokens) != 3 {
		t.Errorf("Expected 3 tokens, got %d", len(tokens))
	}

	if tokens[0].Type != lexer.TokenProduct {
		t.Errorf("Expected TokenProduct, got %s", tokens[0].Type)
	}

	if tokens[1].Type != lexer.TokenIdentifier {
		t.Errorf("Expected TokenIdentifier, got %s", tokens[1].Type)
	}

	if tokens[2].Type != lexer.TokenEOF {
		t.Errorf("Expected TokenEOF, got %s", tokens[2].Type)
	}
}

func TestParser(t *testing.T) {
	source := `product BookingSystem`

	fdlGrammar := grammar.NewFDLGrammar()
	parser := NewParser(fdlGrammar, source, "test.fdl")

	doc, err := parser.Parse()
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	if doc == nil {
		t.Fatal("Expected non-nil document")
	}

	docNode, ok := doc.(*grammar.DocumentNode)
	if !ok {
		t.Fatal("Expected DocumentNode")
	}

	if docNode.ProductName != "BookingSystem" {
		t.Errorf("Expected ProductName 'BookingSystem', got '%s'", docNode.ProductName)
	}
}

func TestParserWithVision(t *testing.T) {
	source := `
product BookingSystem

vision
    A modern booking system.
`

	fdlGrammar := grammar.NewFDLGrammar()
	parser := NewParser(fdlGrammar, source, "test.fdl")

	doc, err := parser.Parse()
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	docNode, ok := doc.(*grammar.DocumentNode)
	if !ok {
		t.Fatal("Expected DocumentNode")
	}

	if docNode.Vision == nil {
		t.Error("Expected Vision node")
	}
}

func TestParserWithFeature(t *testing.T) {
	source := `
product BookingSystem

feature AppointmentBooking
    story BookAppointment
`

	fdlGrammar := grammar.NewFDLGrammar()
	parser := NewParser(fdlGrammar, source, "test.fdl")

	doc, err := parser.Parse()
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	docNode, ok := doc.(*grammar.DocumentNode)
	if !ok {
		t.Fatal("Expected DocumentNode")
	}

	if len(docNode.Features) != 1 {
		t.Errorf("Expected 1 feature, got %d", len(docNode.Features))
	}

	if docNode.Features[0].Name != "AppointmentBooking" {
		t.Errorf("Expected feature name 'AppointmentBooking', got '%s'", docNode.Features[0].Name)
	}
}

func TestWDLParser(t *testing.T) {
	source := `workflow DevelopmentPipeline
    pipeline MainPipeline
        stage Discovery
            processor DiscoveryProcessor`

	wdlGrammar := grammar.NewWDLGrammar()
	parser := NewParser(wdlGrammar, source, "test.wdl")

	doc, err := parser.Parse()
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	docNode, ok := doc.(*grammar.WorkflowDocumentNode)
	if !ok {
		t.Fatal("Expected WorkflowDocumentNode")
	}

	if docNode.WorkflowName != "DevelopmentPipeline" {
		t.Errorf("Expected workflow name 'DevelopmentPipeline', got '%s'", docNode.WorkflowName)
	}

	if len(docNode.Pipelines) != 1 {
		t.Errorf("Expected 1 pipeline, got %d", len(docNode.Pipelines))
	}
}

func TestWDLParserWithTriggers(t *testing.T) {
	source := `workflow MainWorkflow
    on ProductUpdated
        pipeline MainPipeline`

	wdlGrammar := grammar.NewWDLGrammar()
	parser := NewParser(wdlGrammar, source, "test.wdl")

	doc, err := parser.Parse()
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	docNode, ok := doc.(*grammar.WorkflowDocumentNode)
	if !ok {
		t.Fatal("Expected WorkflowDocumentNode")
	}

	if len(docNode.Triggers) != 1 {
		t.Errorf("Expected 1 trigger, got %d", len(docNode.Triggers))
	}

	if docNode.Triggers[0].EventName != "ProductUpdated" {
		t.Errorf("Expected trigger event 'ProductUpdated', got '%s'", docNode.Triggers[0].EventName)
	}
}

func TestPMFParser(t *testing.T) {
	source := `processor_manifest CodeGenerator
    version 1.0
    author John Doe
    capability code_generation`

	pmfGrammar := grammar.NewPMFGrammar()
	parser := NewParser(pmfGrammar, source, "test.pmf")

	doc, err := parser.Parse()
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	docNode, ok := doc.(*grammar.ProcessorManifestNode)
	if !ok {
		t.Fatal("Expected ProcessorManifestNode")
	}

	if docNode.Name != "CodeGenerator" {
		t.Errorf("Expected manifest name 'CodeGenerator', got '%s'", docNode.Name)
	}

	if docNode.Version == nil {
		t.Error("Expected Version node")
	}

	if docNode.Version.Value != "1.0" {
		t.Errorf("Expected version '1.0', got '%s'", docNode.Version.Value)
	}

	if len(docNode.Capabilities) != 1 {
		t.Errorf("Expected 1 capability, got %d", len(docNode.Capabilities))
	}
}

func TestGoldenExample_TodoAppFDL(t *testing.T) {
	path := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}

	p := NewParser(grammar.NewFDLGrammar(), string(data), path)
	node, err := p.Parse()
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	doc, ok := node.(*grammar.DocumentNode)
	if !ok {
		t.Fatalf("expected *grammar.DocumentNode, got %T", node)
	}

	if doc.ProductName != "TodoApp" {
		t.Errorf("ProductName = %q, want TodoApp", doc.ProductName)
	}
	if doc.Vision == nil || !strings.Contains(doc.Vision.Text, "cross-platform todo application") {
		t.Errorf("unexpected vision: %+v", doc.Vision)
	}
	if doc.Users == nil || len(doc.Users.Users) != 2 {
		t.Fatalf("expected 2 users, got %+v", doc.Users)
	}
	if len(doc.Users.Users[0].Descriptions) != 3 {
		t.Errorf("expected 3 descriptions for User, got %d", len(doc.Users.Users[0].Descriptions))
	}
	if doc.Constraints == nil || len(doc.Constraints.Items) != 3 {
		t.Fatalf("expected 3 constraints, got %+v", doc.Constraints)
	}
	if doc.Constraints.Items[0].Name != "MaxLatency" || doc.Constraints.Items[0].Value != "100ms" {
		t.Errorf("unexpected first constraint: %+v", doc.Constraints.Items[0])
	}
	if len(doc.Features) != 4 {
		t.Fatalf("expected 4 features, got %d", len(doc.Features))
	}
	if len(doc.Features[0].Stories) != 2 {
		t.Errorf("expected 2 stories in TaskManagement, got %d", len(doc.Features[0].Stories))
	}
	createTodo := doc.Features[0].Stories[0]
	if len(createTodo.Requirements) != 3 {
		t.Errorf("expected 3 requirements in CreateTodo, got %d", len(createTodo.Requirements))
	}
	if len(createTodo.Acceptance) != 4 {
		t.Errorf("expected 4 acceptance lines in CreateTodo, got %d", len(createTodo.Acceptance))
	}
	if len(createTodo.Architecture) != 2 {
		t.Errorf("expected 2 top-level architecture nodes in CreateTodo, got %d", len(createTodo.Architecture))
	}
	if len(createTodo.Tests) != 2 || createTodo.Tests[0].Kind != "Unit" {
		t.Errorf("unexpected tests in CreateTodo: %+v", createTodo.Tests)
	}
	if doc.Implementation == nil || doc.Implementation.Groups["Backend"]["Language"] != "Go 1.22+" {
		t.Errorf("unexpected implementation: %+v", doc.Implementation)
	}
	if doc.Release == nil || len(doc.Release.Versions) != 1 || doc.Release.Versions[0].Version != "v1.0" {
		t.Errorf("unexpected release: %+v", doc.Release)
	}

	if diags := Validate(doc); len(diags) != 0 {
		t.Errorf("expected 0 validation diagnostics, got %v", diags)
	}
}

func TestGoldenExample_BookingSystemFDL(t *testing.T) {
	path := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "booking-system.fdl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}

	p := NewParser(grammar.NewFDLGrammar(), string(data), path)
	node, err := p.Parse()
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	doc := node.(*grammar.DocumentNode)
	if doc.ProductName != "BookingAutomation" {
		t.Errorf("ProductName = %q, want BookingAutomation", doc.ProductName)
	}
	if len(doc.Features) != 5 {
		t.Fatalf("expected 5 features, got %d", len(doc.Features))
	}
	if doc.Users == nil || len(doc.Users.Users) != 3 {
		t.Errorf("expected 3 users, got %+v", doc.Users)
	}
	if doc.Constraints == nil || len(doc.Constraints.Items) != 5 {
		t.Errorf("expected 5 constraints, got %+v", doc.Constraints)
	}
	if doc.Release == nil || len(doc.Release.Versions) != 3 {
		t.Errorf("expected 3 release versions, got %+v", doc.Release)
	}
	if doc.Implementation == nil || doc.Implementation.Groups["Frontend"]["UI Library"] != "shadcn/ui" {
		t.Errorf("unexpected Frontend UI Library: %+v", doc.Implementation)
	}

	if diags := Validate(doc); len(diags) != 0 {
		t.Errorf("expected 0 validation diagnostics, got %v", diags)
	}
}

func TestGoldenExample_FeatureDevelopmentWDL(t *testing.T) {
	path := filepath.Join("..", "..", "..", "fenix-examples", "wdl", "feature-development.wdl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}

	p := NewParser(grammar.NewWDLGrammar(), string(data), path)
	node, err := p.Parse()
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	doc := node.(*grammar.WorkflowDocumentNode)
	if doc.WorkflowName != "FeatureDevelopment" {
		t.Errorf("WorkflowName = %q, want FeatureDevelopment", doc.WorkflowName)
	}
	if len(doc.Triggers) != 1 || doc.Triggers[0].PipelineName != "FeaturePipeline" {
		t.Errorf("unexpected triggers: %+v", doc.Triggers)
	}
	if len(doc.Pipelines) != 1 || len(doc.Pipelines[0].Stages) != 6 {
		t.Fatalf("expected 1 pipeline with 6 stages, got %+v", doc.Pipelines)
	}

	implStage := doc.Pipelines[0].Stages[2]
	if implStage.Fanout == nil || implStage.Fanout.Strategy != "wait-all" || len(implStage.Fanout.Processors) != 2 {
		t.Errorf("unexpected Implementation fanout: %+v", implStage.Fanout)
	}
	if implStage.Fanout.Processors[0].Policy.Resources.MaxWorkers != "5" {
		t.Errorf("expected BackendProcessor max-workers=5, got %+v", implStage.Fanout.Processors[0].Policy.Resources)
	}

	reviewStage := doc.Pipelines[0].Stages[4]
	if reviewStage.Gate == nil || reviewStage.Gate.Name != "HumanApproval" || reviewStage.Gate.Timeout != "24h" {
		t.Errorf("unexpected Review gate: %+v", reviewStage.Gate)
	}

	if diags := Validate(doc); len(diags) != 0 {
		t.Errorf("expected 0 validation diagnostics, got %v", diags)
	}
}

func TestGoldenExample_StandardSaaSDevelopmentWDL(t *testing.T) {
	path := filepath.Join("..", "..", "..", "fenix-examples", "wdl", "standard-saas-development.wdl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}

	p := NewParser(grammar.NewWDLGrammar(), string(data), path)
	node, err := p.Parse()
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	doc := node.(*grammar.WorkflowDocumentNode)
	if doc.WorkflowName != "StandardSaaSDevelopment" {
		t.Errorf("WorkflowName = %q, want StandardSaaSDevelopment", doc.WorkflowName)
	}
	if len(doc.Triggers) != 3 {
		t.Errorf("expected 3 triggers, got %d", len(doc.Triggers))
	}
	if len(doc.Pipelines) != 3 {
		t.Fatalf("expected 3 pipelines, got %d", len(doc.Pipelines))
	}
	if len(doc.Pipelines[0].Stages) != 7 {
		t.Errorf("expected 7 stages in MainSaaSPipeline, got %d", len(doc.Pipelines[0].Stages))
	}

	qaStage := doc.Pipelines[0].Stages[5]
	if qaStage.Fanout == nil || qaStage.Fanout.Strategy != "quorum" || qaStage.Fanout.Minimum != "2" || len(qaStage.Fanout.Processors) != 3 {
		t.Errorf("unexpected QualityAssurance fanout: %+v", qaStage.Fanout)
	}

	if diags := Validate(doc); len(diags) != 0 {
		t.Errorf("expected 0 validation diagnostics, got %v", diags)
	}
}

func TestPMFSpec105Example(t *testing.T) {
	source := `
processor RequirementsProcessor

version 2.1
api 1.0

dependencies
    runtime >= 1.0
    kernel >= 1.0

capabilities
    - reasoning
    - planning
    - validation

contracts
    consumes
        - ProductIR
        - StandardsIR
    produces
        - RequirementsIR
    guarantees
        - DeterministicOutput

inference
    profile high_reasoning
        temperature 0.0
        context large
        stream true
`
	p := NewParser(grammar.NewPMFGrammar(), source, "requirements.pmf")
	node, err := p.Parse()
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	doc := node.(*grammar.ProcessorManifestNode)
	if doc.Name != "RequirementsProcessor" || doc.Version.Value != "2.1" || doc.APIVersion != "1.0" {
		t.Errorf("unexpected header: %+v", doc)
	}
	if len(doc.Capabilities) != 3 {
		t.Errorf("expected 3 capabilities, got %d", len(doc.Capabilities))
	}
	if doc.Contracts == nil || len(doc.Contracts.Consumes) != 2 || len(doc.Contracts.Produces) != 1 {
		t.Errorf("unexpected contracts: %+v", doc.Contracts)
	}
	if doc.Inference == nil || doc.Inference.Profile != "high_reasoning" || doc.Inference.Settings["temperature"] != "0.0" {
		t.Errorf("unexpected inference: %+v", doc.Inference)
	}
}

func TestValidationDetectsErrors(t *testing.T) {
	t.Run("FDL typo and misplaced story", func(t *testing.T) {
		src := `
product BrokenApp

story OrphanStory
    requirement
        Should fail at top level
`
		p := NewParser(grammar.NewFDLGrammar(), src, "broken.fdl")
		_, err := p.Parse()
		if err == nil {
			t.Fatal("expected syntax error for top-level story outside feature")
		}
	})

	t.Run("WDL missing dependency and cycle", func(t *testing.T) {
		src := `
workflow BrokenFlow

on Event
    pipeline MissingPipe

pipeline MainPipe

stage A
    depends B
    processor ProcA

stage B
    depends A
    processor ProcB
`
		p := NewParser(grammar.NewWDLGrammar(), src, "broken.wdl")
		node, err := p.Parse()
		if err != nil {
			t.Fatalf("unexpected syntax error: %v", err)
		}
		diags := Validate(node)
		if len(diags) < 2 {
			t.Fatalf("expected missing pipeline + cycle diagnostics, got %v", diags)
		}
	})
}
