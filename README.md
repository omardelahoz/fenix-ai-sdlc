# 🔥 Fénix AI SDLC

> **The Self-Managing, Self-Verifying AI-Native Engineering Operating System**

Fénix is an **AI-Native SDLC Operating System** designed to autonomously plan, build, verify, and deliver software across both **new (*Greenfield*)** and **existing (*Brownfield*)** repositories — in **any technology stack** (`.NET`, `Node/React/Angular`, `Flutter`, `Python`, `Go`, etc.).

Rather than acting as a rigid static template runner or an unverified single-turn prompt wrapper, Fénix combines:
- **Declarative Engineering Specifications (`FDL`, `WDL`, `PMF`)** compiled into a canonical Engineering IR,
- **A Self-Managing Dynamic Orchestrator ([ADR-0023](fenix-docs/adr/0023-self-managing-agentic-runtime.md))** that inspects the repository, checks local host prerequisites (*Environment Preflight*), selects the required specialist agents dynamically, and pauses to ask the user (`ask_user`) whenever context or environment setup is missing,
- **Tool-Using Specialist Agents** governed by **18 centralized SHA-256 verified policies ([ADR-0020](fenix-docs/adr/0020-engineering-governance-agents-and-policies.md))** and **3-tier `ExecutionGuard` security ([ADR-0022](fenix-docs/adr/0022-execution-guard-and-permission-model.md))**,
- **Adaptive Rigor & Open-Round Definition Readiness ([ADR-0025](fenix-docs/adr/0025-adaptive-rigor-and-definition-readiness.md))** with `Light / Standard / Deep` tracks, `DEF-01..DEF-08` maturity scoring, unlimited clarification questions, mandatory independent audit (`DefinitionAudit`), and explicit human override (*Aprobar y continuar*),
- **Native Agent Delegation Runner & Cross-Model Continuity ([ADR-0026](fenix-docs/adr/0026-native-agent-delegation-runner.md))** (`native-stage` default for `codex-cli`, `claude-cli`, `antigravity-cli`, `gemini-cli`) backed by living `_fenix/ROADMAP.md`, `_fenix/handoff-context.md`, and `_fenix/decisions.json`,
- **Mandatory Self-Verification** (real build, real test suites, security scans, and bounded self-healing or upstream handoffs when a check fails), and
- **Enterprise ALM Integration ([ADR-0024](fenix-docs/adr/0024-azure-devops-boards-and-repos-integration.md))** for Azure DevOps Boards (Epics, Stories, Tasks) and Repos (Pull Requests).

---

## 🚀 The Fénix Language System

Fénix introduces three domain-specific languages that form the heart of the system:

- **FDL (Fénix Definition Language):** Describes **WHAT** the product is (Entities, UI, Architecture).
- **WDL (Workflow Definition Language):** Describes **HOW** engineering workflows execute (Pipelines, CI/CD).
- **PMF (Processor Manifest Format):** Describes **HOW** plugins and processors integrate into the platform.

These languages are processed by a custom-built, industrial-grade compiler pipeline that features a Lexer, Parser, AST, Binder, and Semantic Model. 

---

## ⚙️ The Compiler Pipeline

Fénix's biggest innovation is its execution pipeline. Instead of sending raw text to an LLM, Fénix compiles declarative DSLs into structured Intermediate Representations (IR):

```text
FDL / WDL / PMF
       │
       ▼
 Fénix Language System (Lexer, Parser, AST, Binder)
       │
       ▼
 Canonical Language IR
       │
       ▼
 Engineering IR Builder
       │
       ▼
   Fénix Runtime
       │
       ▼
   Execution (AI Agents / Adapters)
```

---

## 🏗 Architecture (Self-Managing & Self-Verifying Cycle)

```text
                  Fénix AI SDLC
           CLI • LSP • Web Mission Control
                         │
                         ▼
       Repository Scanner + Environment Preflight
      (Greenfield / Brownfield • SDKs • Docker • DBs)
                         │
                         ▼
             Dynamic SDLC Orchestrator
   (Rigor Track • Adaptive Plan • Agents • Policies)
                         │
        ┌────────────────┴────────────────┐
        ▼                                 ▼
  native-stage (default)           react-json (fallback)
  codex / claude / agy / gemini    API / Ollama / dry-run
  WorkDir = ProjectRoot            ExecutionGuard (ALLOW/ASK/DENY)
  15m timeout • Live fenix.log     Real Tools & Skills
        └────────────────┬────────────────┘
                         ▼
   Open-Round Definition Readiness + DefinitionAudit (DEF-08)
   Handoff Loop Guard • Auto-Return • Orphan Recovery • Cancel
   Unlimited ask_user • Human Gates • Aprobar y continuar
                         │
                         ▼
       Living Continuity Artifacts (`_fenix/`)
    (ROADMAP.md • handoff-context.md • decisions.json)
                         │
                         ▼
   Verified Delivery • Azure DevOps Boards & Repos PR
```

---

## 🧠 Product Memory (Knowledge Graph)

Product Memory in Fénix is not just a document database. It is a rich, structured **Knowledge Graph** containing:

- Specifications & Requirements
- Architecture & Decisions (ADRs)
- The compiled Semantic Model
- Generated Artifacts
- The Engineering IR
- Historical Versions

This completely eliminates context loss, allowing any AI model to seamlessly jump into a project months later and understand the exact state of the system.

---

## 🎯 The Real Differentiator

What makes Fénix fundamentally different from tools like Cursor, Claude Code, Aider, or OpenHands?

- **Custom Compiler:** A bespoke Language System built from scratch.
- **Three DSLs:** FDL, WDL, and PMF to model the entire SDLC.
- **Canonical IR & Engineering IR:** Structured representations instead of raw text prompts.
- **Declarative Architecture:** You declare the end-state, Fénix figures out the execution.
- **Decoupled Runtime:** The Language System is cleanly separated from the Multi-Agent Execution Runtime.
- **Advanced Product Memory:** True semantic understanding of the software product.
- **Model Agnostic:** Swap Claude, Gemini, or local LLMs seamlessly under the Fénix Runtime.

## 🌐 Model & Auth Agnostic Architecture (Subscriptions, Local LLMs & API Keys)

Fénix separates the execution engine from AI providers (`contracts.AIProvider`), allowing you to work with **your existing AI subscriptions**, **local LLMs**, or **API keys** without modifying your FDL/WDL/PMF files (see [ADR-0018](fenix-docs/adr/0018-provider-auth-and-subscriptions.md)).

### Supported Authentication Modes

| Mode | Providers | How It Authenticates | Best For |
|------|-----------|----------------------|----------|
| **Subscriptions (CLI Bridge)** | `antigravity-cli`, `codex-cli`, `claude-cli`, `gemini-cli`, `custom-cli` | Official CLI OAuth session (`agy login`, `codex login`, `claude login`, `gemini`) | Daily local development with Antigravity, ChatGPT Plus/Pro, Claude Pro/Max, or Gemini subscriptions — **no API key needed** |
| **Local LLMs** | `ollama` | Localhost (no credentials) | Free, private, offline execution |
| **API Keys (HTTP)** | `claude`, `openai`, `gemini`, `antigravity` | Env vars (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`) | CI/CD pipelines & headless servers |
| **Dry Run** | `dry-run` | Deterministic offline engine | Testing & validation without LLM calls |

### Quick Provider Setup (Subscriptions)

```bash
# 1. Detect installed subscription CLIs, Ollama, and API keys on your machine
go run ./cmd/fenix providers

# 2. Set your default subscription provider (saved in ~/.fenix/config.json or ./fenix.json)
go run ./cmd/fenix providers use antigravity-cli --global   # or codex-cli / claude-cli / gemini-cli

# 3. Run Fénix using your subscription automatically (no --provider flag or API key needed)
go run ./cmd/fenix run fenix-examples/fdl/todo-app.fdl
```

### How It Works

The Fénix Runtime uses adapters to communicate with different AI providers:

```text
Fénix Runtime
    │
    ├─→ Subscription CLI Bridge (codex-cli, claude-cli, gemini-cli, custom-cli)
    ├─→ Local LLM Adapter (ollama)
    ├─→ Direct HTTP Adapters (claude, openai, gemini, antigravity)
    └─→ DryRun Provider (deterministic offline)
```

This architecture allows you to:
- Switch between AI providers without changing your FDL/WDL files
- Use different models for different tasks (e.g., Claude for architecture, local LLM for code generation)
- Mix and match providers in a single workflow
- Add new AI platforms as they emerge

---

## 📁 Repository Structure

```text
fenix-ai-sdlc/
├── cmd/
│   └── fenix/          # CLI entrypoint (new, validate, build, run, generate, approve, agents, policy, projects, providers, lsp, ui)
├── core/
│   ├── internal/       # Kernel & compiler internals (parser, grammar, lexer, binder, CST, CLI bridge)
│   └── pkg/            # Reusable platform packages
│       ├── agents/         # Agent manifest loader & layered overrides (.fenix/agents/)
│       ├── boards/         # ALM providers (Azure DevOps Boards & Repos, Entra ID / PAT)
│       ├── brownfield/     # Repository scanner & stack detection
│       ├── clarification/  # Pre-flight clarification sessions (ADR-0017)
│       ├── codegen/        # Real source code emitter
│       ├── config/         # Provider & global config (~/.fenix/config.json)
│       ├── contracts/      # Core AIProvider & kernel interfaces
│       ├── envcheck/       # Host Environment Preflight & Windows PATH refresh
│       ├── host/           # Workspace & compiler host
│       ├── ir/             # Canonical & Engineering IR builders
│       ├── kernel/         # ExecutionPackage & runtime primitives
│       ├── lsp/            # FDL/WDL/PMF Language Server over stdio
│       ├── parser/         # Public parser API
│       ├── policies/       # Go-native SHA-256 PolicyResolver
│       ├── readiness/      # Adaptive Rigor & DEF-01..DEF-08 Definition Readiness assessor
│       ├── runtime/        # DynamicOrchestrator, native-stage runner, AgentLoop, continuity (ROADMAP.md)
│       ├── security/       # 3-tier ExecutionGuard (ALLOW/ASK/DENY)
│       ├── storage/        # SQLite multi-project persistence (~/.fenix/fenix.db)
│       ├── tools/          # Tool registry, executor & UTF-8-safe truncation
│       ├── ui/             # Embedded Mission Control Web Dashboard (HTTP + SSE)
│       ├── validators/     # Deterministic test/build validators
│       └── wizard/         # Interactive `fenix new` project wizard
├── fenix-system/       # 9 core SDLC agents, 18 policies, policy-manifest.json & bundle validator
├── fenix-docs/         # SPECs (series-000..400), ADRs (0000..0026), and integration guides
├── fenix-examples/     # Sample FDL, WDL, and PMF projects
├── go.work             # Go workspace (./cmd/fenix, ./core)
└── Taskfile.yml        # Build, test, lint, and formatting tasks
```

---

## 📚 Documentation

### Getting Started

- **[QUICKSTART.md](QUICKSTART.md)** - Understand Fénix in 5 minutes
- **[DEVELOPER_GUIDE.md](DEVELOPER_GUIDE.md)** - Complete developer guide (setup, architecture, contribution)
- **[ROADMAP.md](ROADMAP.md)** - Implementation roadmap by phases

### Technical Specifications

- **[SPEC-000](fenix-docs/spec/series-000/)** - Kernel API Contracts (ExecutionPackage, Memory Manager)
- **[SPEC-100](fenix-docs/spec/series-100/)** - Engineering Runtime & IR (FDL/WDL/PMF Semantics)
- **[SPEC-200](fenix-docs/spec/series-200/)** - Repository Layout & Build System
- **[SPEC-300](fenix-docs/spec/series-300/)** - Language System Architecture (Lexer, Parser, AST, Binder)
- **[SPEC-400](fenix-docs/spec/series-400/)** - Compiler Host Architecture (Workspace, Snapshots, Scheduler)

### Architecture Decisions

- **[ADRs](fenix-docs/adr/)** - Architecture Decision Records (Operating Model, Domain Model, etc.)

### Examples

- **[FDL Examples](fenix-examples/fdl/)** - Product definition examples (Booking System, Todo App)
- **[WDL Examples](fenix-examples/wdl/)** - Workflow definition examples (SaaS Development, Feature Development)

### Integration

- **[Integration Guide](fenix-docs/INTEGRATION.md)** - How to integrate with Claude, Antigravity, OpenAI, and other AI providers

## 🤝 Contributing

Fénix is currently in the implementation phase following the [ROADMAP.md](ROADMAP.md).

We welcome contributions! Please read the [DEVELOPER_GUIDE.md](DEVELOPER_GUIDE.md) for:
- Environment setup
- Code standards
- Testing guidelines
- Contribution workflow

### Current Focus & Implemented Capabilities

- **Kernel & Language System:** Stabilized Kernel (`core/internal/kernel`), indentation-aware Lexer, FDL/WDL/PMF grammars, Binder, semantic validation, golden tests, and LSP server (`fenix lsp`).
- **Runtime, Code Generation & Subscriptions:** `EngineeringIR`, 4 Core Processors, `WDLEngine` (DAG, `fanout`, retries, `Approve / Request Changes / Reject` human gates), real source code emitter (`fenix generate`), interactive project wizard (`fenix new`), and Subscription CLI Bridge (`antigravity-cli`, `codex-cli`, `claude-cli`, `gemini-cli`, `ollama`, `dry-run`).
- **Engineering Governance ([ADR-0020](fenix-docs/adr/0020-engineering-governance-agents-and-policies.md)):** 9 core SDLC agents v1.2.0 (including `ui-ux-designer` for HTML/XAML/React/Flutter), 2-layer project overrides (`.fenix/agents/` & `.fenix/policies/`), 18 centralized policies (including Policy #18 `definition-readiness` / `DEF-01..DEF-08`) verified by the Go-native SHA-256 `PolicyResolver` (`fenix policy verify`), real code emission + `AutoTestSuiteValidator` (`go test -cover` / `npm test`) with a bounded **Self-Healing Loop** inside `WDLEngine`, and structured `PASS / FAIL / NOT RUN / N/A` gate evidence.
- **Mission Control Web Dashboard ([ADR-0019](fenix-docs/adr/0019-web-dashboard-mission-control.md)):** Master-Detail pipeline view, live SSE progress, Definition Readiness panel (`Track`, `Round`, `DEF-01..DEF-08`), live interconnected agent graph (merging `handoff_history` + `tool_log`), exact stage failure banner with *Retry Stage*, Markdown Preview/Raw viewer, interactive spotlight tour, verified policy & validation evidence tables, and integrated Gate decision controls (`fenix ui`).
- **Multi-Project Persistence ([ADR-0021](fenix-docs/adr/0021-sqlite-persistence-and-multi-project-registry.md)):** Global SQLite registry (`~/.fenix/fenix.db`) managing multiple registered projects, execution history, settings, and per-project permissions (`fenix projects list | add | remove`).
- **Self-Managing & Self-Verifying Execution ([ADR-0023](fenix-docs/adr/0023-self-managing-agentic-runtime.md)):** Dynamic Orchestrator (Greenfield + Brownfield, multi-stack), host Environment Preflight, provider-agnostic Agentic Tool-Use Loop under `ExecutionGuard` (including safe project `git` subcommands auto-allowed and UTF-8-safe output truncation), mid-flight `ask_user`, handoff loop guards (blocking self-handoffs and repeating cycles), automatic return after forward handoffs, orphaned `Running` plan recovery on restart, and deterministic verification before advancing.
- **Azure DevOps Integration ([ADR-0024](fenix-docs/adr/0024-azure-devops-boards-and-repos-integration.md)):** Decoupled `BoardProvider` architecture for syncing Epics, User Stories, Tasks, and Pull Requests in Azure DevOps Boards & Repos — automatically reusing local `az login` Entra ID Bearer tokens with zero PAT required.
- **Adaptive Rigor & Iterative Definition Readiness ([ADR-0025](fenix-docs/adr/0025-adaptive-rigor-and-definition-readiness.md)):** Automatic `Light (65%) / Standard (80%) / Deep (90%)` classification, open-round `Requirements` maturation with no fixed question cap across all 9 agents, deterministic `DEF-01..DEF-08` evaluation, independent `DefinitionAudit` (`solution-architect`), and human *Aprobar y continuar* override logged in `_fenix/decisions.json`.
- **Native Agent Delegation & Cross-Model Continuity ([ADR-0026](fenix-docs/adr/0026-native-agent-delegation-runner.md)):** Stage-level `native-stage` execution by default for subscription CLIs (configurable via `FENIX_EXECUTION_MODE=native-stage|react-json`, `WorkDir = ProjectRoot`, refreshed Windows `PATH`, 15m timeout, `POST /api/orchestrate/cancel`, `workspace-write` for authoring roles / `read-only` for `code-reviewer`), plus living `_fenix/ROADMAP.md` and `_fenix/handoff-context.md` continuity across restarts and model switches.

Quick verification from the repository root:

```bash
go test ./...
go run ./cmd/fenix validate fenix-examples
go run ./cmd/fenix policy verify
go run ./cmd/fenix ui --dir fenix-examples   # Opens Mission Control at http://localhost:4321
```

See [ROADMAP.md](ROADMAP.md), [ADR-0000](fenix-docs/adr/0000-operating-model.md), [ADR-0019](fenix-docs/adr/0019-web-dashboard-mission-control.md), [ADR-0020](fenix-docs/adr/0020-engineering-governance-agents-and-policies.md), [ADR-0021](fenix-docs/adr/0021-sqlite-persistence-and-multi-project-registry.md), [ADR-0022](fenix-docs/adr/0022-execution-guard-and-permission-model.md), [ADR-0023](fenix-docs/adr/0023-self-managing-agentic-runtime.md), [ADR-0024](fenix-docs/adr/0024-azure-devops-boards-and-repos-integration.md), [ADR-0025](fenix-docs/adr/0025-adaptive-rigor-and-definition-readiness.md), and [ADR-0026](fenix-docs/adr/0026-native-agent-delegation-runner.md) for full details.

---

## 📄 License

License to be defined.
