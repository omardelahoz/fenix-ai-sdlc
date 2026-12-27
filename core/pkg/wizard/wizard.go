package wizard

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/config"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/host"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
)

// NewProjectOptions configures creating a new Fénix project workspace.
type NewProjectOptions struct {
	Name         string
	Dir          string
	Idea         string
	ProviderName string
	Model        string
	Provider     contracts.AIProvider // Optional live provider to synthesize FDL from Idea
	GenerateCode bool
}

// NewProjectResult summarizes the scaffolded workspace.
type NewProjectResult struct {
	ProjectDir   string
	ProductName  string
	FDLPath      string
	WDLPath      string
	ConfigPath   string
	CodeDir      string
	UsedLLM      bool
	CodeFiles    int
	VersionToken string
}

// CreateProject scaffolds a complete, validated Fénix project (product.fdl, workflow.wdl,
// fenix.json, and optionally initial generated source code).
func CreateProject(ctx context.Context, opts NewProjectOptions) (*NewProjectResult, error) {
	productIdent := toPascalIdent(opts.Name)
	if productIdent == "" {
		return nil, fmt.Errorf("project name is required")
	}

	dir := opts.Dir
	if dir == "" {
		dir = toSlug(opts.Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create project directory %s: %w", dir, err)
	}

	idea := strings.TrimSpace(opts.Idea)
	if idea == "" {
		idea = fmt.Sprintf("Modern software product %s built declaratively with Fénix AI SDLC.", productIdent)
	}

	providerName := opts.ProviderName
	if providerName == "" {
		providerName = "dry-run"
	}

	// Build product.fdl (optionally synthesized via LLM with automatic validation + fallback).
	fdlContent := buildDefaultFDL(productIdent, idea)
	usedLLM := false
	if opts.Provider != nil && opts.Provider.ProviderName() != "dry-run" {
		if synthesized, ok := trySynthesizeFDL(ctx, opts.Provider, productIdent, idea); ok {
			fdlContent = synthesized
			usedLLM = true
		}
	}

	fdlPath := filepath.Join(dir, "product.fdl")
	if err := os.WriteFile(fdlPath, []byte(fdlContent), 0o644); err != nil {
		return nil, fmt.Errorf("failed to write %s: %w", fdlPath, err)
	}
	// Preserve full Markdown description in PROJECT_SPEC.md when provided.
	if strings.Contains(idea, "\n") || strings.Contains(idea, "#") {
		_ = os.WriteFile(filepath.Join(dir, "PROJECT_SPEC.md"), []byte(idea+"\n"), 0o644)
	}

	wdlContent := buildDefaultWDL(productIdent)
	wdlPath := filepath.Join(dir, "workflow.wdl")
	if err := os.WriteFile(wdlPath, []byte(wdlContent), 0o644); err != nil {
		return nil, fmt.Errorf("failed to write %s: %w", wdlPath, err)
	}

	cfgPath := filepath.Join(dir, "fenix.json")
	if err := config.SaveFile(cfgPath, &config.Config{
		DefaultProvider: providerName,
		DefaultModel:    opts.Model,
	}); err != nil {
		return nil, fmt.Errorf("failed to write %s: %w", cfgPath, err)
	}

	// Validate the newly scaffolded workspace immediately.
	ws, err := host.LoadWorkspace(dir)
	if err != nil {
		return nil, fmt.Errorf("workspace validation error: %w", err)
	}
	if ws.Validation != nil && ws.Validation.HasErrors() {
		return nil, fmt.Errorf("generated workspace failed validation")
	}

	res := &NewProjectResult{
		ProjectDir:   dir,
		ProductName:  productIdent,
		FDLPath:      fdlPath,
		WDLPath:      wdlPath,
		ConfigPath:   cfgPath,
		UsedLLM:      usedLLM,
		VersionToken: ws.VersionToken,
	}

	if opts.GenerateCode {
		codeDir := filepath.Join(dir, "src")
		genRes, genErr := runtime.RunGenerate(ctx, runtime.CodeGenOptions{
			FDLPath:   fdlPath,
			OutDir:    filepath.Join(dir, "_fenix", "artifacts"),
			TargetDir: codeDir,
			Provider:  runtime.NewDryRunProvider(),
			Apply:     true,
		})
		if genErr != nil {
			return nil, fmt.Errorf("initial code generation failed: %w", genErr)
		}
		res.CodeDir = codeDir
		res.CodeFiles = len(genRes.Changes)
	}

	return res, nil
}

func trySynthesizeFDL(ctx context.Context, provider contracts.AIProvider, productIdent, idea string) (string, bool) {
	prompt := contracts.Prompt{
		SystemMessage: `You are the Fénix FDL Architect. Convert the user's product idea into a valid FDL (Fénix Definition Language) file.
Output ONLY valid FDL (4-space indentation, no markdown fences, no commentary).
Required structure:
product <ProductName>

vision
    <2-3 lines describing the vision>

users
    <RoleName>
        <responsibility>

constraints
    <ConstraintName>: <value>

feature <FeatureName>
    story <StoryName>
        requirement
            <at least 2 requirements>
        acceptance
            Given <context>
            When <action>
            Then <outcome>
        architecture
            API
                <ServiceName>
        tests
            Unit: <test description>

implementation
    Backend
        Language: TBD (defined by user and Architecture)
    Frontend
        Framework: TBD (defined by user and Architecture)

release
    v1.0
        MVP scope`,
		UserMessage: fmt.Sprintf("Product name: %s\nIdea: %s", productIdent, idea),
	}

	resp, err := provider.Chat(ctx, prompt)
	if err != nil {
		return "", false
	}

	candidate := stripCodeFences(resp.Text)
	valRes := parser.ValidateSource(parser.LangFDL, candidate, "product.fdl")
	if valRes.HasErrors() {
		return "", false
	}
	return strings.TrimSpace(candidate) + "\n", true
}

func stripCodeFences(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if nl := strings.Index(s, "\n"); nl >= 0 {
			s = s[nl+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
	}
	return strings.TrimSpace(s)
}

func sanitizeVisionLine(idea string) string {
	var parts []string
	for _, line := range strings.Split(strings.ReplaceAll(idea, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(strings.TrimLeft(line, "#-*• "))
		if t != "" {
			parts = append(parts, t)
		}
	}
	joined := strings.Join(parts, " - ")
	if joined == "" {
		return "Modern software product built with Fenix AI SDLC"
	}
	if len(joined) > 220 {
		joined = joined[:220]
	}
	return joined
}

func buildDefaultFDL(productIdent, idea string) string {
	visionLine := sanitizeVisionLine(idea)
	return fmt.Sprintf(`# Fénix Definition Language (FDL)
# Generated by fenix new

product %s

vision
    %s

users
    User
        Interacts with core product workflows
        Manages personal data and preferences

    Admin
        Configures system settings and monitors health

constraints
    MaxLatency: 200ms
        Core API operations must remain fast and responsive

    Security: OAuth2
        Authenticated access with role-based permissions

feature CoreWorkflow
    story PrimaryFlow
        requirement
            User can create and manage core domain items
            System validates all inputs before persistence
            System records audit metadata for changes
        acceptance
            Given an authenticated user
            When they submit a valid request
            Then the system persists the change and returns confirmation
        architecture
            API
                CoreService
                    Handles business rules and validation
            Database
                PrimaryDatabase
                    Stores persistent domain records (engine defined in Architecture)
        tests
            Unit: Input validation and core business logic
            Integration: End-to-end persistence flow

implementation
    Backend
        Language: TBD (confirmed via Clarification and Architecture)
        Database: TBD (confirmed via Clarification and Preflight)

    Frontend
        Framework: TBD (confirmed via Clarification and Architecture)

release
    v1.0
        MVP with core workflow and automated tests
`, productIdent, visionLine)
}

func buildDefaultWDL(productIdent string) string {
	return fmt.Sprintf(`# Fénix Workflow Definition Language (WDL)
# Full SDLC pipeline (ADR-0023)

workflow %sWorkflow

on ProductUpdated
    pipeline MainPipeline

pipeline MainPipeline

stage Discovery
    processor DiscoveryProcessor

stage Requirements
    depends Discovery
    processor RequirementsProcessor

stage Architecture
    depends Requirements
    processor ArchitectureProcessor
    gate HumanApproval
        timeout 24h
        approvers
            SolutionArchitect

stage Database
    depends Architecture
    processor DatabaseProcessor

stage Design
    depends Architecture
    processor UIUXProcessor

stage Implementation
    depends Database
    depends Design
    processor BackendProcessor
    processor FrontendProcessor

stage Testing
    depends Implementation
    processor TestProcessor

stage Review
    depends Testing
    processor CodeReviewProcessor
    gate HumanApproval
        timeout 24h
        approvers
            TechLead

stage Deployment
    depends Review
    processor DeploymentProcessor
`, productIdent)
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func toSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "fenix-app"
	}
	return b.String()
}

func toPascalIdent(s string) string {
	var b strings.Builder
	capNext := true
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			capNext = true
			continue
		}
		if capNext {
			b.WriteRune(unicode.ToUpper(r))
			capNext = false
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
