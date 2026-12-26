package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/config"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/host"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/lsp"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/parser"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/policies"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/storage"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ui"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/wizard"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "init":
		handleInit()
	case "new":
		handleNew(os.Args[2:])
	case "execute":
		handleExecute()
	case "status":
		handleStatus()
	case "validate":
		handleValidate(os.Args[2:])
	case "build":
		handleBuild(os.Args[2:])
	case "run":
		handleRun(os.Args[2:])
	case "generate":
		handleGenerate(os.Args[2:])
	case "approve", "resume":
		handleApprove(os.Args[2:])
	case "agents":
		handleAgents(os.Args[2:])
	case "policy":
		handlePolicy(os.Args[2:])
	case "projects":
		handleProjects(os.Args[2:])
	case "workspace":
		handleWorkspace(os.Args[2:])
	case "emit":
		handleEmit(os.Args[2:])
	case "providers":
		handleProviders(os.Args[2:])
	case "lsp":
		handleLSP()
	case "ui":
		handleUI(os.Args[2:])
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Printf("Unknown command: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Fénix AI SDLC - Command Line Interface")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  fenix <command> [options]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  new [name]          Interactive wizard to create a new Fénix project from an idea")
	fmt.Println("  init                Initialize the Fénix Kernel")
	fmt.Println("  execute             Execute a sample task")
	fmt.Println("  status              Show kernel status")
	fmt.Println("  validate <paths...> Validate .fdl, .wdl, and .pmf files or directories")
	fmt.Println("  build <file.fdl>    Compile an FDL file into a SPEC-110 EngineeringIR artifact")
	fmt.Println("  run <file.fdl|wdl>  Run an FDL vertical slice or a WDL pipeline DAG")
	fmt.Println("  generate <file.fdl> Emit real source code files (preview by default; --apply to write)")
	fmt.Println("  approve [options]   Approve a suspended WDL gate and resume execution (alias: resume)")
	fmt.Println("  agents [dir]        List available agent profiles (default: fenix-system/agents)")
	fmt.Println("  policy verify [dir] Verify policy-manifest.json, SHA-256 hashes, controls, and bindings")
	fmt.Println("  projects [subcmd]   Manage global multi-project registry (list | add <path> | remove <id>)")
	fmt.Println("  workspace [dir]     Inspect a workspace (files, version token, symbols, WDL triggers)")
	fmt.Println("  emit <EventName>    Publish an event on the EventBus to trigger matching WDL pipelines")
	fmt.Println("  providers [use ...] Detect subscription CLIs/local/API providers or set default provider")
	fmt.Println("  lsp                 Start the Fénix Language Server (LSP over stdio for VS Code/editors)")
	fmt.Println("  ui [--dir] [--port] Launch the local Mission Control Web Dashboard (http://localhost:4321)")
	fmt.Println("  help                Show this help message")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  fenix validate fenix-examples/")
	fmt.Println("  fenix build fenix-examples/fdl/todo-app.fdl")
	fmt.Println("  fenix run fenix-examples/fdl/todo-app.fdl --provider dry-run")
	fmt.Println("  fenix run fenix-examples/wdl/feature-development.wdl --fdl fenix-examples/fdl/todo-app.fdl")
	fmt.Println("  fenix approve --by TechLead --comment \"LGTM\"")
}

func handleInit() {
	fmt.Println("Initializing Fénix Kernel...")

	k := kernel.NewKernel()

	ctx := context.Background()
	if err := k.Initialize(ctx); err != nil {
		log.Fatalf("Failed to initialize kernel: %v", err)
	}

	fmt.Println("✓ Kernel initialized successfully")
	fmt.Printf("✓ Current state: %s\n", k.State())

	// Register state transition callback
	k.OnTransition(func(from, to contracts.KernelState) {
		fmt.Printf("  State transition: %s → %s\n", from, to)
	})

	// Shutdown
	if err := k.Shutdown(ctx); err != nil {
		log.Fatalf("Failed to shutdown kernel: %v", err)
	}

	fmt.Println("✓ Kernel shutdown complete")
}

func handleExecute() {
	fmt.Println("Executing sample task...")

	k := kernel.NewKernel()

	ctx := context.Background()
	if err := k.Initialize(ctx); err != nil {
		log.Fatalf("Failed to initialize kernel: %v", err)
	}
	defer k.Shutdown(ctx)

	// Create a sample execution package
	pkg := &contracts.ExecutionPackage{
		Metadata: contracts.PackageMetadata{
			ID:            "pkg-001",
			Version:       "v1",
			SchemaVersion: "1.0",
			KernelVersion: "0.1.0",
			TraceID:       "trace-123",
			CorrelationID: "corr-456",
		},
		Task: contracts.TaskDescriptor{
			ID:   "task-001",
			Type: "GenerateCode",
		},
		Executor: contracts.ExecutorDescriptor{
			ID:           "executor-001",
			Type:         "Agent",
			Version:      "1.0",
			Capabilities: []string{"code_generation", "architecture"},
		},
		Snapshot: contracts.ExecutionSnapshot{
			AstNodes:         []string{"node-1", "node-2"},
			MemoryReferences: []string{"ref-1", "ref-2"},
		},
		Policies: contracts.ExecutionPolicies{
			MaxTokens:           100000,
			MaxFiles:            100,
			MaxAstDepth:         50,
			CompressionStrategy: "gzip",
			RetryPolicy: contracts.RetryConfig{
				MaxRetries:      3,
				BackoffStrategy: "exponential",
			},
		},
		Resources: contracts.ResourceAllocation{
			Provider:        "claude-3.5-sonnet",
			EstimatedTokens: 50000,
			ReservedTokens:  60000,
			EstimatedCost:   0.15,
			Priority:        1,
			Deadline:        time.Now().Add(30 * time.Minute),
		},
		Contracts: contracts.Contracts{
			ExpectedFormat:  "json",
			JsonSchema:      "{}",
			ValidationRules: []string{"required_fields", "type_check"},
		},
	}

	// Execute the package
	handle, err := k.Execute(ctx, pkg)
	if err != nil {
		log.Fatalf("Failed to execute: %v", err)
	}

	fmt.Println("✓ Task executed successfully")
	fmt.Printf("  Package ID: %s\n", handle.PackageID)
	fmt.Printf("  Version: %s\n", handle.CurrentVersion)
	fmt.Printf("  Attempt: %d\n", handle.Attempt)
	fmt.Printf("  Status: %s\n", handle.Status)
	fmt.Printf("  Phase: %s\n", handle.CurrentPhase)
	fmt.Printf("  Duration: %v\n", handle.Duration)
}

func handleStatus() {
	fmt.Println("Fénix Kernel Status")

	k := kernel.NewKernel()

	ctx := context.Background()
	if err := k.Initialize(ctx); err != nil {
		log.Fatalf("Failed to initialize kernel: %v", err)
	}
	defer k.Shutdown(ctx)

	fmt.Printf("  State: %s\n", k.State())
	fmt.Printf("  Active Handles: %d\n", len(k.ListHandles()))
}

func handleValidate(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: fenix validate <file-or-dir> [more paths...]")
		os.Exit(1)
	}

	var files []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "✗ %s: %v\n", arg, err)
			os.Exit(1)
		}
		if info.IsDir() {
			err = filepath.WalkDir(arg, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if d.IsDir() {
					return nil
				}
				ext := strings.ToLower(filepath.Ext(path))
				if ext == ".fdl" || ext == ".wdl" || ext == ".pmf" {
					files = append(files, path)
				}
				return nil
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "✗ %s: %v\n", arg, err)
				os.Exit(1)
			}
		} else {
			files = append(files, arg)
		}
	}

	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "No .fdl, .wdl, or .pmf files found.")
		os.Exit(1)
	}

	wsRes, err := parser.ValidateWorkspace(files)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Validation error: %v\n", err)
		os.Exit(1)
	}

	failed := 0
	for _, res := range wsRes.Files {
		if res.HasErrors() {
			fmt.Printf("✗ %s (%s)\n", res.FilePath, res.Language)
			for _, d := range res.Diagnostics {
				fmt.Printf("    %s\n", d.String())
			}
			failed++
		} else {
			fmt.Printf("✓ %s (%s) — %s\n", res.FilePath, res.Language, res.Summary)
			for _, d := range res.Diagnostics {
				fmt.Printf("    %s\n", d.String())
			}
		}
	}

	bindingErrors := 0
	for _, d := range wsRes.BindingDiagnostics {
		if d.Severity == "error" {
			bindingErrors++
		}
	}
	if bindingErrors > 0 {
		fmt.Printf("\n✗ Cross-file binding & WDL↔PMF contracts (%d symbols, %d bindings, %d errors):\n",
			wsRes.SymbolCount, wsRes.BindingCount, bindingErrors)
		for _, d := range wsRes.BindingDiagnostics {
			fmt.Printf("    %s\n", d.String())
		}
	} else if len(wsRes.Files) > 1 {
		fmt.Printf("\n✓ Cross-file binding & WDL↔PMF contracts: %d symbols, %d bindings, 0 errors\n",
			wsRes.SymbolCount, wsRes.BindingCount)
	}

	fmt.Printf("\nValidated %d file(s): %d passed, %d failed\n", len(wsRes.Files), len(wsRes.Files)-failed, failed)
	if failed > 0 || bindingErrors > 0 {
		os.Exit(1)
	}
}

func handleBuild(args []string) {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	outDir := fs.String("out", filepath.Join("_fenix", "artifacts"), "Output directory for generated artifacts")

	// Allow positional file before or after flags
	filePath, flagArgs := extractPositionalArg(args)
	_ = fs.Parse(flagArgs)
	if filePath == "" && fs.NArg() > 0 {
		filePath = fs.Arg(0)
	}
	if filePath == "" {
		fmt.Fprintln(os.Stderr, "Usage: fenix build <file.fdl> [--out <dir>]")
		os.Exit(1)
	}

	res, err := runtime.RunBuild(filePath, *outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Build failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Compiled %s — %s\n", filePath, res.ValidationSummary)
	fmt.Printf("  Artifact ID:   %s\n", res.Artifact.ID)
	fmt.Printf("  Artifact Hash: %s\n", res.Artifact.Metadata.Hash)
	fmt.Printf("  Dependencies:  %d graph edges\n", len(res.EngineeringIR.Dependencies))
	fmt.Printf("  Output:        %s\n", res.ArtifactPath)
}

func handleRun(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	outDir := fs.String("out", filepath.Join("_fenix", "artifacts"), "Output directory for generated artifacts")
	providerName := fs.String("provider", "", "AI provider (defaults to fenix.json / ~/.fenix/config.json / dry-run)")
	model := fs.String("model", "", "Model name (optional, uses provider default)")
	fdlInput := fs.String("fdl", "", "Optional FDL file to compile as input EngineeringIR for WDL runs")
	pipelineName := fs.String("pipeline", "", "Specific WDL pipeline name to run (optional)")
	eventName := fs.String("event", "", "WDL trigger event name to select pipeline (optional)")
	autoApprove := fs.Bool("auto-approve", false, "Automatically approve WDL human approval gates")
	noCache := fs.Bool("no-cache", false, "Bypass SHA-256 artifact cache and force re-execution")
	agentID := fs.String("agent", "", "Optional agent profile ID from fenix-system/agents")
	agentsDir := fs.String("agents-dir", filepath.Join("fenix-system", "agents"), "Directory containing agent profiles")

	filePath, flagArgs := extractPositionalArg(args)
	_ = fs.Parse(flagArgs)
	if filePath == "" && fs.NArg() > 0 {
		filePath = fs.Arg(0)
	}
	if filePath == "" {
		fmt.Fprintln(os.Stderr, "Usage: fenix run <file.fdl|file.wdl> [--provider dry-run|ollama|claude] [--fdl <file.fdl>] [--pipeline <name>] [--event <name>] [--auto-approve] [--out <dir>]")
		os.Exit(1)
	}

	provider, err := resolveProvider(*providerName, *model)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Provider configuration error: %v\n", err)
		os.Exit(1)
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	if ext == ".wdl" {
		gateHandler := runtime.SuspendOnGateHandler
		if *autoApprove {
			gateHandler = runtime.AutoApproveGateHandler
		}

		fmt.Printf("Running WDL workflow %s (provider: %s, auto-approve: %v)...\n", filePath, provider.ProviderName(), *autoApprove)
		report, runErr := runtime.RunWDL(context.Background(), runtime.WDLRunOptions{
			WDLPath:      filePath,
			FDLPath:      *fdlInput,
			PipelineName: *pipelineName,
			EventName:    *eventName,
			OutDir:       *outDir,
			Provider:     provider,
			GateHandler:  gateHandler,
		})
		if runErr != nil {
			fmt.Fprintf(os.Stderr, "✗ WDL execution failed: %v\n", runErr)
			os.Exit(1)
		}

		printWorkflowReport(report)
		return
	}

	var agentSpec *agents.AgentSpec
	if *agentID != "" {
		agentSpec, err = agents.FindAgent(*agentsDir, *agentID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "✗ Agent error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Loaded agent profile: %s (%s v%s)\n", agentSpec.Name, agentSpec.Role, agentSpec.Version)
	}

	fmt.Printf("Running Fénix pipeline on %s (provider: %s)...\n", filePath, provider.ProviderName())
	res, err := runtime.RunPipelineWithOptions(context.Background(), runtime.PipelineOptions{
		FDLPath:  filePath,
		OutDir:   *outDir,
		Provider: provider,
		Agent:    agentSpec,
		NoCache:  *noCache,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Pipeline failed: %v\n", err)
		os.Exit(1)
	}

	cacheLabel := "MISS"
	if res.CacheHit {
		cacheLabel = "HIT (reused cached ArchitectureIR)"
	}

	fmt.Printf("✓ Pipeline completed (%s)\n", res.Build.ValidationSummary)
	fmt.Printf("  Cache:           %s\n", cacheLabel)
	fmt.Printf("  Kernel Handle:   %s [%s] (%v)\n", res.Handle.PackageID, res.Handle.Status, res.Handle.Duration)
	fmt.Printf("  EngineeringIR:   %s (%s)\n", res.Build.Artifact.ID, res.Build.ArtifactPath)
	fmt.Printf("  ArchitectureIR:  %s (%s)\n", res.ArchitectureArtifact.ID, res.ArchitectureJSONPath)
	fmt.Printf("  Blueprint MD:    %s\n", res.BlueprintMDPath)
	printDashboardHint()
}

func handleGenerate(args []string) {
	fs := flag.NewFlagSet("generate", flag.ExitOnError)
	outDir := fs.String("out", filepath.Join("_fenix", "artifacts"), "Output directory for IR artifacts")
	targetDir := fs.String("target", "", "Target directory for generated source files (default: _fenix/generated/<product>)")
	providerName := fs.String("provider", "", "AI provider (defaults to fenix.json / ~/.fenix/config.json / dry-run)")
	model := fs.String("model", "", "Model name (optional)")
	agentID := fs.String("agent", "", "Optional agent profile ID from fenix-system/agents")
	agentsDir := fs.String("agents-dir", filepath.Join("fenix-system", "agents"), "Directory containing agent profiles")
	apply := fs.Bool("apply", false, "Write generated files to disk (default: preview only)")

	filePath, flagArgs := extractPositionalArg(args)
	_ = fs.Parse(flagArgs)
	if filePath == "" && fs.NArg() > 0 {
		filePath = fs.Arg(0)
	}
	if filePath == "" {
		fmt.Fprintln(os.Stderr, "Usage: fenix generate <file.fdl> [--target <dir>] [--apply] [--provider ...] [--agent <id>]")
		os.Exit(1)
	}

	provider, err := resolveProvider(*providerName, *model)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Provider configuration error: %v\n", err)
		os.Exit(1)
	}

	var agentSpec *agents.AgentSpec
	if *agentID != "" {
		agentSpec, err = agents.FindAgent(*agentsDir, *agentID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "✗ Agent error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Loaded agent profile: %s (%s v%s)\n", agentSpec.Name, agentSpec.Role, agentSpec.Version)
	}

	mode := "PREVIEW (pass --apply to write files)"
	if *apply {
		mode = "APPLY"
	}
	fmt.Printf("Generating code from %s (provider: %s, mode: %s)...\n", filePath, provider.ProviderName(), mode)

	res, err := runtime.RunGenerate(context.Background(), runtime.CodeGenOptions{
		FDLPath:   filePath,
		OutDir:    *outDir,
		TargetDir: *targetDir,
		Provider:  provider,
		Agent:     agentSpec,
		Apply:     *apply,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Code generation failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ CodeBundleIR %s (%d files) → %s\n", res.Artifact.ID, len(res.Changes), res.TargetDir)
	for _, ch := range res.Changes {
		fmt.Printf("  [%-9s] %-42s (%d lines)\n", ch.Action, ch.Path, ch.Lines)
	}
	fmt.Printf("  Artifact: %s\n", res.ArtifactPath)
	if !res.Applied {
		fmt.Printf("\nPreview only — re-run with --apply to write files to %s\n", res.TargetDir)
	}
	printDashboardHint()
}

func handleApprove(args []string) {
	fs := flag.NewFlagSet("approve", flag.ExitOnError)
	reportPath := fs.String("report", filepath.Join("_fenix", "artifacts", "workflow-run.json"), "Path to suspended workflow-run.json")
	approvedBy := fs.String("by", "", "Approver name or role (defaults to first gate approver)")
	comment := fs.String("comment", "", "Optional approval comment")
	providerName := fs.String("provider", "", "AI provider (defaults to fenix.json / ~/.fenix/config.json / dry-run)")
	model := fs.String("model", "", "Model name (optional)")
	autoApproveNext := fs.Bool("auto-approve", false, "Automatically approve any subsequent gates")
	_ = fs.Parse(args)

	provider, err := resolveProvider(*providerName, *model)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Provider configuration error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Approving gate and resuming workflow from %s...\n", *reportPath)
	report, err := runtime.ResumeWDL(context.Background(), runtime.ResumeOptions{
		ReportPath:      *reportPath,
		ApprovedBy:      *approvedBy,
		Comment:         *comment,
		Provider:        provider,
		AutoApproveNext: *autoApproveNext,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Resume failed: %v\n", err)
		os.Exit(1)
	}

	printWorkflowReport(report)
}

func printWorkflowReport(report *runtime.WorkflowRunReport) {
	fmt.Printf("✓ Workflow %q → Pipeline %q [%s] (%v)\n", report.WorkflowName, report.PipelineName, report.Status, report.Duration)
	for _, st := range report.Stages {
		extra := ""
		if st.FanoutStrategy != "" {
			extra = fmt.Sprintf(" [fanout: %s, %d processors]", st.FanoutStrategy, len(st.Processors))
		}
		if st.Gate != nil {
			if st.Gate.Approved {
				extra += fmt.Sprintf(" [gate approved by %s]", st.Gate.ApprovedBy)
			} else {
				extra += " [gate: SUSPENDED awaiting human approval]"
			}
		}
		fmt.Printf("  • Stage %-18s %-10s (%v)%s\n", st.StageName, st.Status, st.Duration, extra)
	}
	if report.PendingGate != nil {
		fmt.Printf("  ⏸ Pending Gate: %s on stage %q (approvers: %s)\n",
			report.PendingGate.GateName, report.PendingGate.StageName, strings.Join(report.PendingGate.Approvers, ", "))
		fmt.Printf("    Run: fenix approve --report %s --by %s\n", report.ArtifactPath, firstOrDefault(report.PendingGate.Approvers, "Approver"))
	}
	if report.ArtifactPath != "" {
		fmt.Printf("  Report Artifact: %s\n", report.ArtifactPath)
	}
}

func firstOrDefault(items []string, fallback string) string {
	if len(items) > 0 {
		return items[0]
	}
	return fallback
}

func handleAgents(args []string) {
	dir := filepath.Join("fenix-system", "agents")
	if len(args) > 0 {
		dir = args[0]
	}

	list, err := agents.LoadAllAgents(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Failed to load agents from %s: %v\n", dir, err)
		os.Exit(1)
	}

	fmt.Printf("Fénix Agents (%s) — %d loaded:\n\n", dir, len(list))
	for _, a := range list {
		fmt.Printf("  • %s (%s) — role: %s, v%s\n", a.ID, a.Name, a.Role, a.Version)
		if a.Mission != "" {
			fmt.Printf("    Mission:   %s\n", a.Mission)
		}
		if len(a.Forbidden) > 0 {
			fmt.Printf("    Forbidden: %s\n", strings.Join(a.Forbidden, ", "))
		}
	}
}

func handleWorkspace(args []string) {
	dir := "fenix-examples"
	if len(args) > 0 {
		dir = args[0]
	}

	ws, err := host.LoadWorkspace(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Failed to load workspace %s: %v\n", dir, err)
		os.Exit(1)
	}

	status := "VALID"
	if ws.Validation.HasErrors() {
		status = "ERRORS"
	}

	fmt.Printf("Fénix Workspace: %s [%s]\n", ws.RootDir, status)
	fmt.Printf("  Version Token: %s\n", ws.VersionToken)
	fmt.Printf("  Documents:     %d FDL, %d WDL, %d PMF\n", len(ws.FDLFiles), len(ws.WDLFiles), len(ws.PMFFiles))
	fmt.Printf("  Symbols:       %d declared, %d bindings\n", ws.Validation.SymbolCount, ws.Validation.BindingCount)
	fmt.Printf("  Event Triggers (%d):\n", len(ws.Triggers))
	for _, ev := range ws.EventNames() {
		for _, tb := range ws.Triggers[ev] {
			fmt.Printf("    • on %-20s → %s.%s (%s)\n", ev, tb.WorkflowName, tb.PipelineName, tb.WDLPath)
		}
	}
}

func handleEmit(args []string) {
	fs := flag.NewFlagSet("emit", flag.ExitOnError)
	dir := fs.String("dir", "fenix-examples", "Workspace root directory")
	fdlPath := fs.String("fdl", "", "Optional FDL file override")
	outDir := fs.String("out", filepath.Join("_fenix", "artifacts"), "Output directory for generated artifacts")
	providerName := fs.String("provider", "", "AI provider (defaults to fenix.json / ~/.fenix/config.json / dry-run)")
	model := fs.String("model", "", "Model name (optional)")
	autoApprove := fs.Bool("auto-approve", false, "Automatically approve WDL human approval gates")

	eventName, flagArgs := extractPositionalArg(args)
	_ = fs.Parse(flagArgs)
	if eventName == "" && fs.NArg() > 0 {
		eventName = fs.Arg(0)
	}
	if eventName == "" {
		fmt.Fprintln(os.Stderr, "Usage: fenix emit <EventName> [--dir <workspace>] [--fdl <file.fdl>] [--provider ...] [--auto-approve]")
		os.Exit(1)
	}

	provider, err := resolveProvider(*providerName, *model)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Provider configuration error: %v\n", err)
		os.Exit(1)
	}

	ch, err := host.NewCompilerHost(*dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Workspace error: %v\n", err)
		os.Exit(1)
	}

	gateHandler := runtime.SuspendOnGateHandler
	if *autoApprove {
		gateHandler = runtime.AutoApproveGateHandler
	}

	fmt.Printf("Emitting event %q on workspace %s (%s)...\n", eventName, ch.Workspace.RootDir, ch.Workspace.VersionToken)
	reports, err := ch.Emit(context.Background(), eventName, host.EmitOptions{
		FDLPath:     *fdlPath,
		OutDir:      *outDir,
		Provider:    provider,
		GateHandler: gateHandler,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Emit failed: %v\n", err)
		os.Exit(1)
	}

	for _, rep := range reports {
		printWorkflowReport(rep)
	}
}

func resolveProvider(name, model string) (contracts.AIProvider, error) {
	resolvedName, resolvedModel, _ := config.ResolveProviderName(name, model)
	cfg, _ := config.Load()

	switch strings.ToLower(resolvedName) {
	case "", "dry-run":
		return runtime.NewDryRunProvider(), nil
	case "antigravity-cli", "agy-cli", "codex-cli", "claude-cli", "gemini-cli":
		factory := kernel.NewProviderFactory()
		return factory.CreateProvider(strings.ToLower(resolvedName), &contracts.CLIBridgeConfig{
			Model: resolvedModel,
		})
	case "custom-cli":
		if cfg.CustomCLI.Binary == "" {
			return nil, fmt.Errorf("custom-cli requires custom_cli.binary in fenix.json or ~/.fenix/config.json")
		}
		factory := kernel.NewProviderFactory()
		return factory.CreateProvider("custom-cli", &contracts.CLIBridgeConfig{
			Name:      "custom-cli",
			Binary:    cfg.CustomCLI.Binary,
			Args:      cfg.CustomCLI.Args,
			Model:     resolvedModel,
			ModelFlag: cfg.CustomCLI.ModelFlag,
		})
	case "ollama":
		host := os.Getenv("OLLAMA_HOST")
		if host == "" {
			host = "localhost:11434"
		}
		if resolvedModel == "" {
			resolvedModel = "codellama:13b"
		}
		factory := kernel.NewProviderFactory()
		return factory.CreateProvider("ollama", &contracts.OllamaConfig{
			ProviderConfig: contracts.ProviderConfig{
				Model:       resolvedModel,
				MaxTokens:   4096,
				Temperature: 0.2,
				Timeout:     120,
			},
			Host: host,
		})
	case "claude":
		apiKey := os.Getenv("ANTHROPIC_API_KEY")
		if apiKey == "" {
			return nil, fmt.Errorf("ANTHROPIC_API_KEY is required for claude API provider (for Claude Pro/Max subscription use --provider claude-cli)")
		}
		if resolvedModel == "" {
			resolvedModel = "claude-3-5-sonnet-20241022"
		}
		factory := kernel.NewProviderFactory()
		return factory.CreateProvider("claude", &contracts.ClaudeConfig{
			ProviderConfig: contracts.ProviderConfig{
				APIKey:      apiKey,
				Model:       resolvedModel,
				MaxTokens:   4096,
				Temperature: 0.2,
				Timeout:     90,
			},
		})
	case "openai":
		apiKey := os.Getenv("OPENAI_API_KEY")
		if apiKey == "" {
			return nil, fmt.Errorf("OPENAI_API_KEY is required for openai API provider (for ChatGPT Plus/Pro subscription use --provider codex-cli)")
		}
		if resolvedModel == "" {
			resolvedModel = "gpt-4o-mini"
		}
		factory := kernel.NewProviderFactory()
		return factory.CreateProvider("openai", &contracts.OpenAIConfig{
			ProviderConfig: contracts.ProviderConfig{
				APIKey:      apiKey,
				BaseURL:     os.Getenv("OPENAI_BASE_URL"),
				Model:       resolvedModel,
				MaxTokens:   4096,
				Temperature: 0.2,
				Timeout:     90,
			},
			Organization: os.Getenv("OPENAI_ORG_ID"),
		})
	case "gemini":
		apiKey := os.Getenv("GEMINI_API_KEY")
		if apiKey == "" {
			return nil, fmt.Errorf("GEMINI_API_KEY is required for gemini API provider (for Google account subscription use --provider gemini-cli)")
		}
		if resolvedModel == "" {
			resolvedModel = "gemini-2.5-flash"
		}
		factory := kernel.NewProviderFactory()
		return factory.CreateProvider("gemini", &contracts.GeminiConfig{
			ProviderConfig: contracts.ProviderConfig{
				APIKey:      apiKey,
				BaseURL:     os.Getenv("GEMINI_BASE_URL"),
				Model:       resolvedModel,
				MaxTokens:   4096,
				Temperature: 0.2,
				Timeout:     90,
			},
		})
	default:
		return nil, fmt.Errorf("unsupported provider %q (supported: antigravity-cli, codex-cli, claude-cli, gemini-cli, custom-cli, ollama, claude, openai, gemini, dry-run)", resolvedName)
	}
}

func handleProviders(args []string) {
	if len(args) > 0 && args[0] == "use" {
		fs := flag.NewFlagSet("providers use", flag.ExitOnError)
		model := fs.String("model", "", "Default model for this provider")
		global := fs.Bool("global", false, "Save to user config (~/.fenix/config.json) instead of ./fenix.json")

		name, flagArgs := extractPositionalArg(args[1:])
		_ = fs.Parse(flagArgs)
		if name == "" && fs.NArg() > 0 {
			name = fs.Arg(0)
		}
		if name == "" {
			fmt.Fprintln(os.Stderr, "Usage: fenix providers use <provider> [--model <model>] [--global]")
			os.Exit(1)
		}

		targetPath := config.ProjectConfigPath()
		if *global {
			var err error
			targetPath, err = config.UserConfigPath()
			if err != nil {
				fmt.Fprintf(os.Stderr, "✗ Cannot resolve user home directory: %v\n", err)
				os.Exit(1)
			}
		}

		cfg, err := config.LoadFile(targetPath)
		if err != nil {
			cfg = &config.Config{}
		}
		cfg.DefaultProvider = name
		cfg.DefaultModel = *model

		if err := config.SaveFile(targetPath, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "✗ Failed to save %s: %v\n", targetPath, err)
			os.Exit(1)
		}
		fmt.Printf("✓ Default provider set to %q", name)
		if *model != "" {
			fmt.Printf(" (model: %s)", *model)
		}
		fmt.Printf(" in %s\n", targetPath)
		return
	}

	active, activeModel, source := config.ResolveProviderName("", "")
	fmt.Printf("Active Provider: %s", active)
	if activeModel != "" {
		fmt.Printf(" (model: %s)", activeModel)
	}
	fmt.Printf(" [source: %s]\n\n", source)

	fmt.Println("Available Providers:")
	for _, st := range config.DetectProviders() {
		icon := "✗"
		if st.Available {
			icon = "✓"
		}
		fmt.Printf("  %s %-12s [%-16s] %s\n", icon, st.Name, st.Mode, st.Detail)
	}
	fmt.Println("\nTip: set your default subscription provider with:")
	fmt.Println("  fenix providers use antigravity-cli --global")
}

func handleLSP() {
	srv := lsp.NewServer(os.Stdin, os.Stdout)
	if err := srv.Run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "LSP server error: %v\n", err)
		os.Exit(1)
	}
}

func handleNew(args []string) {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	dir := fs.String("dir", "", "Target directory for the new project (default: ./<project-slug>)")
	idea := fs.String("idea", "", "Natural-language description of your product")
	providerName := fs.String("provider", "", "AI provider to configure (e.g., antigravity-cli, codex-cli, dry-run)")
	model := fs.String("model", "", "Default model (optional)")
	genCode := fs.Bool("generate", false, "Generate starter codebase in src/ immediately")
	yes := fs.Bool("yes", false, "Non-interactive mode: accept defaults without prompting")

	name, flagArgs := extractPositionalArg(args)
	_ = fs.Parse(flagArgs)
	if name == "" && fs.NArg() > 0 {
		name = fs.Arg(0)
	}

	reader := bufio.NewScanner(os.Stdin)
	promptLine := func(label, fallback string) string {
		if fallback != "" {
			fmt.Printf("%s [%s]: ", label, fallback)
		} else {
			fmt.Printf("%s: ", label)
		}
		if !reader.Scan() {
			return fallback
		}
		val := strings.TrimSpace(reader.Text())
		if val == "" {
			return fallback
		}
		return val
	}

	if !*yes {
		fmt.Println("🔥 Fénix AI SDLC — New Project Wizard")
		fmt.Println()
		if name == "" {
			name = promptLine("Project name", "MyApp")
		}
		if *idea == "" {
			*idea = promptLine("Describe your product idea (1-2 sentences)", "")
		}
		if *providerName == "" {
			available := []config.ProviderStatus{}
			for _, st := range config.DetectProviders() {
				if st.Available {
					available = append(available, st)
				}
			}
			fmt.Println("\nDetected AI providers on your machine:")
			for i, st := range available {
				fmt.Printf("  [%d] %-16s (%s) — %s\n", i+1, st.Name, st.Mode, st.Detail)
			}
			choice := promptLine("Choose provider number", "1")
			idx, convErr := strconv.Atoi(choice)
			if convErr == nil && idx >= 1 && idx <= len(available) {
				*providerName = available[idx-1].Name
			} else if len(available) > 0 {
				*providerName = available[0].Name
			} else {
				*providerName = "dry-run"
			}
		}
		if !*genCode {
			ans := strings.ToLower(promptLine("Generate starter codebase now? (Y/n)", "y"))
			*genCode = ans == "y" || ans == "yes" || ans == "s" || ans == "si"
		}
	} else {
		if name == "" {
			name = "MyApp"
		}
		if *providerName == "" {
			*providerName = "dry-run"
		}
	}

	var aiProvider contracts.AIProvider
	if *providerName != "" && *providerName != "dry-run" {
		if p, err := resolveProvider(*providerName, *model); err == nil {
			aiProvider = p
		}
	}

	fmt.Printf("\nCreating Fénix project %q (provider: %s)...\n", name, *providerName)
	res, err := wizard.CreateProject(context.Background(), wizard.NewProjectOptions{
		Name:         name,
		Dir:          *dir,
		Idea:         *idea,
		ProviderName: *providerName,
		Model:        *model,
		Provider:     aiProvider,
		GenerateCode: *genCode,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ Failed to create project: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Project %q created and validated [%s]\n", res.ProductName, res.VersionToken)
	fmt.Printf("  Directory: %s\n", res.ProjectDir)
	fmt.Printf("  FDL:       %s\n", res.FDLPath)
	fmt.Printf("  WDL:       %s\n", res.WDLPath)
	fmt.Printf("  Config:    %s (default_provider: %s)\n", res.ConfigPath, *providerName)
	if res.CodeDir != "" {
		fmt.Printf("  Codebase:  %s (%d files generated)\n", res.CodeDir, res.CodeFiles)
	}
	fmt.Println("\nNext steps:")
	fmt.Printf("  cd %s\n", res.ProjectDir)
	fmt.Println("  fenix ui               # Mission Control Dashboard → http://localhost:4321")
	fmt.Println("  fenix run product.fdl")
	fmt.Println("  fenix generate product.fdl --apply")
}

func handleUI(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	dir := fs.String("dir", "", "Workspace directory (auto-detects current dir or fenix-examples)")
	port := fs.Int("port", 4321, "Local HTTP port for Mission Control UI")
	agentsDir := fs.String("agents-dir", filepath.Join("fenix-system", "agents"), "Agents directory")
	outDir := fs.String("out", filepath.Join("_fenix", "artifacts"), "Artifacts directory")
	_ = fs.Parse(args)

	wsDir := *dir
	if wsDir == "" {
		if _, err := os.Stat("product.fdl"); err == nil {
			wsDir = "."
		} else {
			wsDir = "fenix-examples"
		}
	}

	srv := ui.NewServer(wsDir, *agentsDir, *outDir, resolveProvider)
	defer srv.Close()
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	url := fmt.Sprintf("http://localhost:%d", *port)

	fmt.Println("🔥 Fénix AI SDLC — Mission Control Dashboard")
	fmt.Printf("  Workspace: %s\n", wsDir)
	fmt.Printf("  Dashboard: %s\n", url)
	fmt.Println("  Press Ctrl+C to stop")
	fmt.Println()

	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatalf("UI server failed: %v", err)
	}
}

func printDashboardHint() {
	fmt.Println("\n💡 Visualiza el flujo, agentes y artefactos en vivo:")
	fmt.Println("   fenix ui  →  http://localhost:4321")
}

func handlePolicy(args []string) {
	sub := "verify"
	dir := "fenix-system"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		if len(args) > 1 {
			dir = args[1]
		}
	}
	if sub != "verify" {
		fmt.Printf("Unknown policy subcommand %q. Usage: fenix policy verify [dir]\n", sub)
		os.Exit(1)
	}

	report, err := policies.ValidateBundle(dir)
	if err != nil {
		fmt.Printf("❌ Policy bundle verification FAILED: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Policy Bundle Verified (Go native — v%s)\n", report.BundleVersion)
	fmt.Printf("   Manifest SHA-256: %s\n", report.ManifestSHA256)
	fmt.Printf("   Policies: %d | Unique Controls: %d | Bound Agents: %d\n",
		report.PolicyCount, report.ControlCount, report.AgentCount)
	for id, count := range report.AgentPolicyCount {
		fmt.Printf("   - %-20s %d required policies\n", id+":", count)
	}
}

func handleProjects(args []string) {
	db, err := storage.Open("")
	if err != nil {
		fmt.Printf("❌ Failed to open SQLite registry: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	sub := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		args = args[1:]
	}

	switch sub {
	case "list":
		list, err := db.ListProjects()
		if err != nil {
			fmt.Printf("❌ Failed to list projects: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("📦 Fénix Global Project Registry (%s)\n", db.Path())
		if len(list) == 0 {
			fmt.Println("   (no projects registered yet — run: fenix projects add <path>)")
			return
		}
		for _, p := range list {
			fmt.Printf("   - %-18s %-24s %s\n", p.ID, p.Name, p.RootPath)
		}
	case "add":
		if len(args) == 0 {
			fmt.Println("Usage: fenix projects add <path> [--name <name>]")
			os.Exit(1)
		}
		targetPath := args[0]
		name := ""
		for i := 1; i+1 < len(args); i++ {
			if args[i] == "--name" {
				name = args[i+1]
			}
		}
		p, err := db.UpsertProject(name, targetPath, "")
		if err != nil {
			fmt.Printf("❌ Failed to register project: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("✅ Project registered: %s (%s) -> %s\n", p.Name, p.ID, p.RootPath)
	case "remove":
		if len(args) == 0 {
			fmt.Println("Usage: fenix projects remove <id>")
			os.Exit(1)
		}
		if err := db.RemoveProject(args[0]); err != nil {
			fmt.Printf("❌ Failed to remove project %q: %v\n", args[0], err)
			os.Exit(1)
		}
		fmt.Printf("✅ Project %q removed from registry (files on disk untouched)\n", args[0])
	default:
		fmt.Printf("Unknown projects subcommand %q. Usage: fenix projects [list | add <path> | remove <id>]\n", sub)
		os.Exit(1)
	}
}

func extractPositionalArg(args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return "", args
}
