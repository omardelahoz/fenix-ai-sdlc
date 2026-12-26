# ADR-0019: Local Web Dashboard ("Fénix Mission Control" — `fenix ui`)

- **Status:** Accepted
- **Date:** 2026-12-26
- **Deciders:** Fénix Core Architecture

## Context

Fénix compiles declarative DSLs (`FDL`, `WDL`, `PMF`) and orchestrates multi-stage DAG pipelines, parallel `fanout` processors, human approval `gates`, and real code generation. While the CLI (`fenix new`, `fenix run`, `fenix emit`, `fenix approve`, `fenix generate`) is ideal for automation and power users, engineers need an approachable, real-time visual interface to:

1. See **how the SDLC flow is moving** across the WDL DAG (`Pending` → `Running` → `Suspended` → `Completed` / `Failed`).
2. See **who is doing what right now** (active agents/processors, provider used, live EventBus timeline).
3. **Approve human gates in 1 click** while inspecting the generated architecture blueprint.
4. Browse compiled `EngineeringIR`, `ArchitectureIR`, and generated source files without typing long CLI flags.

## Decision

Fénix embeds a zero-dependency local Web Dashboard directly inside the `fenix` Go binary via `embed.FS` (`core/pkg/ui/`), launched with:

```bash
fenix ui [--dir fenix-examples] [--port 4321]
```

### Architecture & Endpoints

- **Zero external frontend runtime:** No Node.js, npm, or separate build step is required for end users.
- **Real-time streaming via SSE:** `WDLEngine` emits lifecycle events (`stage.started`, `processor.started`, `processor.completed`, `stage.completed`, `gate.suspended`, `workflow.completed`) into the UI's `EventBus`, streamed to connected browsers over `GET /api/events` (`text/event-stream`).
- **REST API:**
  - `GET /` — Embedded Mission Control SPA.
  - `GET /api/status` — Workspace metadata, detected subscription/local/API providers, loaded agents (`fenix-system/agents`), last `WorkflowRunReport`, and available artifacts.
  - `GET /api/events` — Server-Sent Events stream of live execution activity.
  - `POST /api/emit` — Triggers a WDL event (`FeatureRequested`, `ProductUpdated`, etc.) asynchronously and streams stage/processor progress live.
  - `POST /api/approve` — Approves a suspended human gate and resumes the pipeline live.
  - `POST /api/generate` — Previews or applies real code generation (`CodeBundleIR`).
  - `GET /api/artifact?name=...` — Reads generated artifacts (`engineering-ir.json`, `architecture-blueprint.md`, `code-bundle-ir.json`, `workflow-run.json`).

### Discoverability in CLI

Commands such as `fenix new`, `fenix run`, `fenix emit`, `fenix generate`, and `fenix workspace` display a concise footer hint reminding users they can open the live Mission Control dashboard via `fenix ui` (`http://localhost:4321`).

## Consequences

### Positive
- Single-binary distribution with instant visual observability and 1-click gate approvals.
- Live visibility into parallel `fanout` execution and agent/processor activity.

### Negative / Trade-offs
- Bound to `127.0.0.1` (localhost) by default for security; multi-user remote hosting would require adding authentication in a future phase.
