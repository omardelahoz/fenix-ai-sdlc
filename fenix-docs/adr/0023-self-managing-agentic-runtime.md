# ADR 0023: Self-Managing & Self-Verifying Agentic Runtime

## Status
Accepted (Implementation Roadmap — Phases 1 to 3)

## Context
In early versions of Fénix AI SDLC, workflows executed as a linear template:
1. A static `workflow.wdl` defined fixed stages (e.g., `Discovery → Requirements → Architecture → Development`).
2. Agents operated as single-turn document generators (`provider.Chat` returning a Markdown artifact), unable to inspect the host environment, edit multi-stack source files directly, run build/test commands mid-task, or pause mid-flight to ask the user clarifying questions.
3. Code generation relied on a fixed language template rather than honoring the stack approved during Architecture or patching existing Brownfield repositories.

While this validated the compiler pipeline, policy governance (`ADR-0020`), and Mission Control UI (`ADR-0019`), real software engineering is **not a rigid template**:
- Projects may be **Greenfield** (starting from scratch in `.NET`, `Node/React/Angular`, `Flutter`, `Python`, `Go`, etc.) or **Brownfield** (existing repositories with established stacks and Git histories).
- Requirements, stack choices, and local host environments (installed SDKs, Docker, database engines) vary per project and per machine.
- Agents must **verify their own work deterministically** (compilation, unit/integration tests, policy controls) before handing off, and must be able to **re-plan, ask the user, or return work upstream** when verification fails.

## Decision
Fénix AI SDLC evolves its execution core into a **Self-Managing & Self-Verifying Agentic Runtime** built on five pillars:

### 1. Dynamic Orchestrator (No Fixed Template Lock-In)
Instead of forcing every project through a static 4-stage pipeline, the **Dynamic Orchestrator** (`core/pkg/runtime/orchestrator.go`):
- Scans the workspace (`brownfield.ScanRepository`) and host machine (`envcheck.RunPreflight`).
- Reads the active agent catalog (`fenix-system/agents/` + project overrides in `.fenix/agents/`, honoring disabled agents and custom roles such as `mobile-developer`).
- Synthesizes an adaptive execution plan tailored to the request:
  - **Greenfield:** full lifecycle (`Discovery → Requirements → Architecture [Gate] → Database + UI/UX → Implementation [Backend + Frontend/Mobile] → Testing [Real QA] → Review [Gate] → Deployment`).
  - **Brownfield:** creates an isolated Git working branch (`brownfield.CreateWorkingBranch`), loads existing codebase context, and dispatches only the required specialists (e.g., Architecture/Impact → Implementation → QA → Code Review → PR).
- Supports **dynamic re-planning & upstream handoffs** when an agent reports a design flaw, missing prerequisite, or verification blocker.

### 2. Provider-Agnostic Tool-Use Loop (`Agentic Loop`)
Fénix supports subscription CLIs (`antigravity-cli`, `claude-cli`, `codex-cli`, `gemini-cli`), local LLMs (`ollama`), and API keys behind the single `contracts.AIProvider.Chat` interface (`ADR-0018`).
Therefore, tool execution uses a **universal JSON Action Envelope** over `Prompt.Messages` rather than vendor-specific function-calling schemas:
- Each agent executes a bounded multi-turn loop (`max_steps = 12` by default, configurable).
- The agent's declared `skills.md` and `role` determine which tools are bound to its session:
  - `list_dir`, `read_file`, `write_file`, `patch_file` (confined to `ProjectRoot`)
  - `run_command` (build, test, lint, migrations)
  - `check_environment` (host SDK/runtime/database preflight)
  - `ask_user` (mid-flight interactive question persisted and surfaced in UI)
  - `handoff` (structured transfer or return to another active agent)
  - `board_sync` (work item & PR sync via `BoardProvider`, see `ADR-0024`)
  - `complete_task` (declares outputs and triggers deterministic self-verification)

### 3. Environment Preflight Check (`core/pkg/envcheck`)
Before implementation or testing begins, Fénix inspects the local machine for required runtimes and services (`go`, `dotnet`, `node`, `npm`, `flutter`, `python`, `docker`, `psql`, `sqlcmd`, `git`, `az`):
- If a required dependency or database engine (e.g. PostgreSQL) is missing, Fénix **does not silently assume it exists or fail opaquely**.
- It pauses via `ask_user` / Environment Gate and presents actionable options (e.g., spin up Docker container, use SQLite for local dev, install SDK, or provide a remote connection string).

### 4. Mandatory Self-Verification & ExecutionGuard Enforcement
- **Every tool invocation** passes through `security.ExecutionGuard` (`ADR-0022`: `ALLOW / ASK / DENY`, with immutable Tier-1 blocks against outside-project deletion, destructive shell commands, host credentials, and direct push to `main`).
- When an agent calls `complete_task`, deterministic validators run automatically (real build, real test suite, `SecretsScanValidator`, `DeliverableExistsValidator`, SHA-256 `PolicyResolutionValidator`).
- **If verification fails**, the stage **cannot** transition to `Completed`:
  1. Real compiler/test/validator error output is fed back into the agent's loop for bounded self-healing (`max_verify_retries = 2`).
  2. If still failing or caused by an upstream design/environment issue, the orchestrator executes an **upstream handoff** or escalates to the user.

### 5. Full Real-Time Observability (Agent Execution Log)
Every tool call, guard decision, command stdout/stderr, touched file, preflight check, and verification result is emitted as a typed SSE event (`env.preflight`, `plan.created`, `tool.started`, `tool.completed`, `agent.ask_user`, `agent.handoff`, `verify.failed`, `verify.passed`) and displayed in Mission Control's per-agent step-by-step log.

## Consequences
- **Positive:**
  - True end-to-end autonomy across any programming language, stack, Greenfield or Brownfield repository.
  - Agents' `skills.md`, `checklist.md`, and `validators.md` become active, enforceable runtime capabilities rather than passive prompt text.
  - Complete transparency: users see every file edited, command run, test executed, and question asked.
- **Negative / Risks:**
  - Multi-turn loops consume more tokens and wall-clock time than single-turn document generation; mitigated via `max_steps`, `max_verify_retries`, and SHA-256 policy deduplication (`ADR-0020`).
  - Strict JSON envelope parsing must handle malformed LLM output gracefully with automatic format-repair prompts.
