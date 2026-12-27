# ADR 0000: Fénix Operating Model

## Status
Accepted

## Context
Before designing technical components (engines, schedulers, agents), Fénix must establish a high-level operational model. The Operating Model describes the end-to-end lifecycle of a Fénix interaction—how an intent is received, translated into actionable tasks, executed, and persisted. 

Fénix is a Software Engineering Operating System. It does not simply "run a prompt"; it manages state, resolves ambiguities, coordinates parallel workstreams, and builds a comprehensive engineering knowledge graph.

## Decision
The Fénix Operating Model follows a **Self-Managing & Self-Verifying End-to-End Cycle** (evolved in [ADR-0023](0023-self-managing-agentic-runtime.md)) rather than a rigid static template:

1. **User Request or Project Intake (CLI / Web Mission Control):** The user creates a new *Greenfield* project, registers an existing *Brownfield* repository, or submits a natural-language request.
2. **Session, Repository & Environment Preflight:** Fénix Core opens a persistent session (SQLite), scans the workspace (`brownfield.ScanRepository`) to detect existing stacks/Git state, and runs an **Environment Preflight** (`envcheck`) to verify installed SDKs, runtimes, and databases on the host.
3. **Intent Resolution & Mid-Flight Clarification:** The engine infers intent (`NewFeature`, `BugFix`, `Improvement`, `Refactor`, `Discovery`). Whenever business scope, tech stack, or local environment prerequisites are missing—either upfront or mid-execution—any agent can pause via `ask_user` (`ADR-0017`) and resume cleanly once answered.
4. **Dynamic Plan Synthesis (No Fixed Template Lock-In):** Instead of always running a static predefined workflow, the **Dynamic Orchestrator** inspects the project state, stack, and active agent catalog (`fenix-system/agents/` + `.fenix/agents/`) to build an adaptive execution plan (calling only the required specialists: Product Analyst, Solution Architect, Database Expert, UI/UX Designer, Backend/Frontend/Mobile Developers, QA Engineer, Code Reviewer, DevOps Engineer).
5. **Agentic Tool-Use Execution (`ExecutionGuard`-Enforced):** Each dispatched specialist runs a bounded multi-turn loop with real tools mapped from its `skills.md` (`read_file`, `write_file`, `patch_file`, `run_command`, `check_environment`, `ask_user`, `handoff`, `board_sync`), with every action gated by `ExecutionGuard` (`ADR-0022`).
6. **Mandatory Self-Verification & Self-Healing Loop:** Before any task can finish, deterministic validators execute real checks (build, unit/integration tests, coverage, `SecretsScanValidator`, SHA-256 policy compliance). If verification fails, real error output is fed back to the agent for bounded self-healing; if caused by a design flaw or missing prerequisite, work is handed back upstream or escalated to the user.
7. **Human Approval Gates & Traceable Artifacts:** High-impact checkpoints (Architecture, Code Review, Release) pause for human review with inline deliverable preview (`Approve / Request Changes / Reject`). Validated outputs, code diffs, and execution logs are persisted as traceable artifacts.
8. **ALM / Board & Repository Synchronization ([ADR-0024](0024-azure-devops-boards-and-repos-integration.md)):** Requirements synchronize with Azure DevOps Boards (Epics → User Stories → Tasks), stage progress updates work-item states, and completed Brownfield/Greenfield changes open a Pull Request on an isolated branch (never pushing directly to `main`).
9. **State Commit & Real-Time Observability:** Every tool call, command output, handoff, and verification result streams live via SSE to Mission Control and is committed to SQLite for full auditability.

## Consequences
- **Positive:** Fénix adapts dynamically to any stack (Greenfield or Brownfield), enforces real executable verification instead of trusting LLM claims, and keeps humans in control via `ask_user`, Approval Gates, and `ExecutionGuard`.
- **Negative:** Requires disciplined Go engineering for bounded agentic loops, strict tool sandboxing, and provider-agnostic structured action parsing across CLI and API providers.
