# ADR 0026: Native Agent Delegation Runner (Director + Stage-Level Execution)

## Status
Accepted (Phases 0–2 implemented and active as default `native-stage`; Phases 3–4 planned)

## Context
Fénix AI SDLC currently executes specialist agents through a custom Go ReAct loop ([`agent_loop.go`](../../core/pkg/runtime/agent_loop.go)) backed by stateless CLI invocations ([`cli_bridge_adapter.go`](../../core/internal/kernel/cli_bridge_adapter.go)). In this design, every single tool action (`read_file`, `list_dir`, `patch_file`, `write_file`, `run_command`) spawns a brand-new CLI subprocess (`codex exec -`, `claude -p`, `agy --print`) and expects exactly one JSON object (`{"thought","action","params"}`).

Measured production runs (e.g., *MochilaApp*, December 2026) revealed concrete limitations that severely throttle the primary agent of Codex, Claude, and Antigravity — independent of MCP or hooks:

1. **Single micro-action per subprocess (lost autonomy & parallelism):** The model cannot read 5 files in parallel, edit 3 modules, and run tests in a single reasoning turn. A task a native agent finishes in 1–3 turns required **55 full CLI invocations** in Fénix's `Frontend` stage.
2. **Stateless calls + O(N²) token/quota growth:** [`formatCLIPrompt`](../../core/internal/kernel/cli_bridge_adapter.go) re-serializes `SystemMessage` + full `Messages[]` + `UserMessage` on every step — **and duplicates the latest message** under `### Input` because `agent_loop.go` sends both `Messages: history` and `UserMessage: history[len(history)-1].Content`. By step 55, `codex-cli` accumulated **~571 KB** of prompt context and exhausted the user's subscription quota.
3. **Windows temp-file spillover at 12 KB:** For `PromptFlag` CLIs (`agy --print`), prompts over 12 KB are written to `%TEMP%\fenix-prompt-*.txt`, forcing an extra internal read indirection on nearly every turn after step 1.
4. **Aggressive output truncation & timeouts:** [`executor.go`](../../core/pkg/tools/executor.go) reads up to `32 KB` in `read_file`, **but truncates `rec.Output` to `4,000 bytes`** (~100 lines) for every tool, blinding the agent on real source files. `cmdTimeout = 60s` also cuts off real `flutter test`, `next build`, `npm install`, or `dotnet restore` runs.
5. **No history compaction:** `history` grows unbounded up to `max_steps = 100` without summarizing already-processed file reads.
6. **Wrong default `WorkDir`:** CLI subprocesses ran inside the Fénix engine repo instead of the target `ProjectRoot`.
7. **Inherited stale `PATH` on Windows:** Child processes miss user-installed runtimes (e.g., `flutter.bat`, `.dotnet\tools`) when `fenix ui` is launched from an older shell session.

## Decision

Adopt a **two-layer hybrid architecture** ("**Fénix as Director & Verifier; Native CLI Agent as Stage Executor**") while keeping the existing Go ReAct loop available as a fallback for API-only / local / stateless providers (e.g., Ollama or raw REST adapters).

```mermaid
flowchart TD
    UI["Mission Control UI (fenix ui)"] --> Orch["DynamicOrchestrator (Go)"]
    Orch -->|"1. Build Stage Brief + Constraints + Plan State"| Runner["StageRunner Interface"]
    Runner -->|"execution_mode = native-stage"| Native["NativeCLIRunner (codex / claude / agy)"]
    Runner -->|"execution_mode = react-json (fallback)"| ReAct["RunAgentLoop (API / Ollama / Dry-run)"]
    Native -->|"WorkDir = ProjectRoot, refreshed PATH"| Repo["Target Repository + Real Toolchain"]
    ReAct --> Repo
    Native -->|"2. StageReport JSON (status, summary, handoff, ask_user)"| Verifier["Deterministic Verifier (Go)"]
    ReAct --> Verifier
    Verifier -->|"build / test / coverage / git diff / handoff guards"| Gate{"Outcome?"}
    Gate -->|"PASS + requires_human_gate"| HumanGate["Human Approval Gate (UI)"]
    Gate -->|"PASS"| Next["Next Stage in OrchestratorPlan"]
    Gate -->|"FAIL (retry <= N)"| Retry["Fix Brief with Real Error Tail"]
    Retry --> Runner
    Gate -->|"handoff / ask_user"| Graph["Handoff Graph + Loop Guard"]
    Graph --> Orch
```

### 1. Clear Separation of Responsibilities

| Responsibility | Owner | Why |
|---|---|---|
| Pipeline orchestration, stage ordering, Rigor Track (ADR-0025), handoff graph & loop guards | **Fénix (Go)** | Deterministic, auditable, provider-agnostic |
| Human Approval Gates, `AwaitingUser` clarifications, Pause/Cancel (`context.WithCancel`), durable logs (`_fenix/fenix.log`) | **Fénix (Go)** | Centralized governance and crash recovery |
| Parallel file reading, planning, multi-file editing, internal context compaction, prompt caching, test-fix iteration inside a single stage | **Native CLI Agent** (`codex`, `claude`, `agy`) | Uses 100% of each vendor's native agent loop and token efficiency |
| Final verification (build, unit tests, coverage thresholds, `git diff`/scope audit, missing-artifact check) | **Fénix (Go)** | Prevents self-certification bias and catches fabricated claims |
| Provider switching & failover (e.g., `codex-cli` quota exhausted → `antigravity-cli`) | **Fénix (Go)** | Resumes cleanly on the next stage or retry using the same workspace on disk |

### 2. Introduce the `StageRunner` Abstraction & Dual Execution Modes

Add a `StageRunner` interface in `core/pkg/runtime` alongside the existing `RunAgentLoop`:

- **`native-stage` (default for subscription CLI providers: `codex-cli`, `claude-cli`, `antigravity-cli`, `gemini-cli`):**
  - Invokes the CLI **once per stage attempt** directly inside `plan.ProjectRoot` (`cmd.Dir = plan.ProjectRoot`) with a refreshed `Machine + User` `PATH` on Windows.
  - Passes a concise, self-contained **Stage Brief** (identity/role, goal, authoritative `orchestrator-plan.json` state, previous stage summaries, acceptance criteria, forbidden paths/commands, and output contract).
  - Lets the native agent execute freely within the stage scope using its own internal loop, caching, and parallel tool calls.
  - Streams live stdout/stderr progress lines directly to `_fenix/fenix.log` and the UI SSE feed (`stage.stream`).
  - Requires a structured final result written to `_fenix/artifacts/stage-result-<stage>.json` (preferred, immune to chatty stdout) or fenced JSON at the end of stdout.
- **`react-json` (fallback for stateless API adapters, Ollama, `dry-run`, or explicit strict sandbox mode):**
  - Keeps `RunAgentLoop` with immediate quick-win fixes (no duplicate `UserMessage`, sliding-window history compaction, separate `read_file` vs `run_command` truncation limits, line-range reads, action batching `"actions": [...]`, configurable `cmdTimeout`).

### 3. Stage Brief & Structured `StageResult` Contract

To prevent hallucinated completion or skipped handoffs, every native stage run communicates through two small, versioned contracts:

**Input — Stage Brief (sent once per stage attempt):**
- `stage_name`, `agent_id`, `goal`, `project_root`
- Authoritative `DynamicOrchestrator` status list (all steps and statuses, preventing agents from stalling on missing external artifacts when prior stages are already `Completed` on disk)
- Compact summaries/paths of upstream deliverables (never full file dumps)
- Applicable policy summary & forbidden boundaries (e.g., do not modify outside scope, do not commit/push unless approved, do not expose secrets)
- Exact path where to write `stage-result-<stage>.json`

**Output — `StageResult` JSON schema:**
```json
{
  "schema_version": "1",
  "status": "completed | ask_user | handoff | blocked",
  "summary": "Concise summary of real work completed and observed verification",
  "files_touched": ["Code/Web/components/Example.tsx"],
  "commands_run": [
    { "command": "pnpm test", "exit_code": 0, "summary": "28/28 passed" }
  ],
  "handoff": {
    "target": "qa-engineer",
    "reason": "Optional when status == handoff"
  },
  "question": {
    "text": "Optional when status == ask_user",
    "options": ["Option A", "Option B"]
  },
  "disclosed_limitations": ["PostgreSQL live migration not run"]
}
```

If a native CLI finishes cleanly (`exit 0`) without producing a valid `StageResult` file or JSON block, Fénix performs **one deterministic recovery inspection** (or marks `status = "blocked"` with captured tail output for user review) rather than fabricating success.

### 4. Deterministic Post-Stage Verification (Trust, but Verify)

Because native CLI agents control their own edits and commands, Fénix moves enforcement from **per-tool interception** to **per-stage boundary verification**:

1. **Snapshot before stage:** Capture workspace fingerprint (`git status --porcelain` / `git diff` hash when Git exists, or lightweight file mtime/size manifest when Git is absent).
2. **After stage exits:**
   - Compute real changed files and verify no forbidden paths/secrets (e.g., `.env`, `infoDB.txt`, credentials, parent directories outside `ProjectRoot`) were modified.
   - Run mandatory deterministic validators for the stage (e.g., `dotnet build/test`, `pnpm typecheck/test/build`, `flutter analyze/test` depending on detected stack) and capture real exit codes and coverage evidence.
   - On failure with retries remaining (`max_verify_retries = 2`), invoke the native runner with a **focused Fix Brief** containing only the failing command tail and relevant diff — **not** the entire prior conversation.
   - Route `handoff` and `ask_user` outcomes through the exact same **handoff loop guard** (`max 6`, no self-handoff, no repeating edge) and **live interconnected agent graph** already built in `orchestrator.go` and `index.html`.

### 5. Per-Provider Native Runner Profiles

| Provider | Non-Interactive Stage Command | Key Flag / Behavior |
|---|---|---|
| `codex-cli` | `codex exec` (in `ProjectRoot`) | Configurable sandbox (`workspace-write` for implementation stages, `read-only` for review/audit stages); supports `resume` for retry fixes |
| `claude-cli` | `claude -p` (in `ProjectRoot`) | Configurable `--allowedTools` / permission mode aligned with stage role; leverages native prompt caching |
| `antigravity-cli` | `agy --print` (in `ProjectRoot`) | Prompt file reference only for brief >12 KB (single read per stage instead of per step); live progress output |
| `gemini-cli` | `gemini -p` (in `ProjectRoot`) | Runs in `ProjectRoot` with role-scoped brief |

> **Note:** Exact approval/sandbox flags MUST match the user's configured project permission policy (`delete_in_project`, `install_dependencies`, `git_push_and_pr`) and default safely to the least privilege appropriate for each stage (`read-only` for `product-analyst`, `solution-architect`, `code-reviewer`; `workspace-write` for `database-expert`, `ui-ux-designer`, `backend-developer`, `frontend-developer`, `qa-engineer`, `devops-engineer`).

### 6. Execution Controls & Observability

- **Real Pause / Cancel:** Wire a per-run `context.WithCancel` inside `Server` + `POST /api/orchestrate/cancel` so users can safely stop a long native stage run and kill its child process tree.
- **Orphan recovery:** Already implemented — orphaned `Running` plans transition to `AwaitingUser` on server restart.
- **Windows `PATH` refresh:** Merge current `Machine` + `User` registry `PATH` values when spawning CLI runners (fixes stale-terminal issues like missing `flutter.bat` or `.dotnet\tools`).
- **Live streaming log:** Append full runner output (rotated by size) to `_fenix/fenix.log` and push lightweight status/progress lines over SSE so the UI never appears "frozen" during a 2–5 minute stage run.
- **Configurable timeouts:** Stage-level timeout (default `15m`, configurable per stage/project) replacing the rigid `180s` single-turn timeout and `60s` command timeout.
- **Per-stage model/effort routing (optional):** Allow mapping heavier models to `Architecture` / `Review` and faster/cheaper models to `UIUX` / `Testing` / retries.
- **Single `skills.md` per agent preserved:** Each agent keeps its existing directory layout (`agent.md`, `behavior.md`, `skills.md`, `checklist.md`, `validators.md`, and policies) — no forced split into multi-file skills.

### 7. Cross-Model Continuity Packet & Living Execution Roadmap (Zero Amnesia)

Switching models mid-project (e.g., `codex-cli` → `antigravity-cli`), hitting quota limits, or restarting `fenix ui` must never leave the next model blind. Because `AgentLoopResult.History` is in-memory only (`json:"-"`), Fénix maintains **three model-agnostic continuity artifacts** inside `<project>/_fenix/`:

| File | Purpose | Updated When |
|---|---|---|
| `_fenix/decisions.json` | Canonical log of every human approval (`HumanGate`, `ExecutionGuard`), `ask_user` answer, and explicit override (mirrored into `fenix.db` `approvals` when available) | On every user decision / answer |
| `_fenix/ROADMAP.md` | **Living human- and LLM-readable execution roadmap** with `[x]` / `[~]` / `[!]` / `[ ]` checkboxes, owner agent, provider used, files touched, active blocker, decisions log, and exact "How to continue" instructions | On every plan creation, stage start/complete/handoff/fail, approval, and provider switch |
| `_fenix/handoff-context.md` | Compact continuity packet (~2–4 KB) combining real `WorkDir`, disk inventory (`docs/`, `Code/`, `infrastructure/`, `_fenix/artifacts/`), Git status, active roadmap, and global decisions | Generated automatically before every stage / resume / provider switch |

Every execution (whether `native-stage` or `react-json`) receives `handoff-context.md` automatically at the start of its brief, so **any model** immediately knows:
1. Where the project files actually live (`WorkDir = ProjectRoot`).
2. What the human already approved or clarified across earlier stages.
3. Which stages are completed, handed off, blocked, or pending in `_fenix/ROADMAP.md`.
4. What the previous model already touched in the current stage and how to resume cleanly.

### 8. Phased Rollout Plan

| Phase | Scope | Impact |
|---|---|---|
| **Phase 0 (Immediate, low risk)** | Fix `formatCLIPrompt` duplicate message, refresh Windows `PATH` on startup, set `WorkDir = ProjectRoot`, add `POST /api/orchestrate/cancel` | Stops wasted quota & stale-PATH failures immediately |
| **Phase 1 (Quick wins on existing loop)** | Separate `read_file` vs `run_command` truncation limits, raise `cmdTimeout` to `180s`, add living `_fenix/ROADMAP.md`, `decisions.json`, and `handoff-context.md` | Eliminates 4 KB blindness and cross-model amnesia |
| **Phase 2 (`NativeCLIRunner` MVP)** | Add `StageRunner` interface, `StageResult` JSON contract, `native-stage` runner for `codex-cli`, `claude-cli`, `antigravity-cli`, live output streaming to `fenix.log`/SSE | **Core Option A delivery:** 55 turns → 1 stage execution |
| **Phase 3 (Hardening & Verification)** | Pre/post workspace snapshot diffing, forbidden-path/secret guard on diff, deterministic post-stage validators, focused Fix Brief retries, role-based `read-only` vs `workspace-write` profiles | Production-grade governance matching Fénix's SDLC guarantees |
| **Phase 4 (Optimization)** | Optional per-stage model/effort selection, native session `resume` for retry loops, execution metrics (duration, estimated cost, pass-on-first-try rate) in Mission Control UI | Full visibility and cost/quality tuning |

## Consequences

### Positive
- **Dramatically faster & cheaper:** Eliminates O(N²) prompt re-sending, duplicate messages, and 50+ cold CLI process launches per stage.
- **Full native LLM capability:** Codex, Claude, and Antigravity use parallel reads, multi-file editing, internal compaction, and prompt caching at 100% strength.
- **Preserves Fénix's core differentiators:** Human Approval Gates, handoff loop guards, interconnected live agent graph, Rigor Tracks (ADR-0025), and independent deterministic verification remain intact.
- **Seamless provider failover:** Exhausting quota on one CLI provider lets the next attempt or stage run on another CLI against the same workspace on disk.
- **Better observability:** Real stdout streaming + durable `_fenix/fenix.log` + explicit `StageResult` eliminate "silent stuck" runs.

### Negative / Trade-offs
- **Coarser-grained runtime security:** Without per-tool Go interception (`ExecutionGuard`), Fénix relies on **stage-scoped sandbox flags** + **pre/post workspace diff auditing** rather than blocking an individual shell command mid-stage. Mitigated by defaulting read/review stages to `read-only`, scoping `WorkDir`, restricting high-risk permissions by profile, and checking diffs after every stage.
- **Higher stage timeout tolerance:** A single native stage may run for several minutes before writing `StageResult`; mitigated by live output streaming, heartbeat timestamps, and real `POST /api/orchestrate/cancel`.
- **Two runner paths to maintain:** Keeping `react-json` alongside `native-stage` adds a thin `StageRunner` interface, but ensures raw API and local Ollama providers continue working cleanly.

### Non-Goals
- Does **not** require MCP servers or vendor-specific hooks (those can be evaluated independently in a future ADR).
- Does **not** remove `RunAgentLoop` for API/Ollama/dry-run providers.
- Does **not** replace Human Approval Gates or independent code/security review.

## Success Metrics
- Average CLI subprocess invocations per implementation stage drops from **30–90 → 1–3** (initial run + at most 2 verification retries).
- Prompt payload growth per stage shifts from **O(N²)** (hundreds of KB) to **bounded single brief** (<20 KB typical).
- Zero silent failures: 100% of stage runs end with a persisted `StageResult` or explicit error tail in `_fenix/fenix.log`.
- Verified workspace isolation: 0 unauthorized edits outside `ProjectRoot` or secret files.
