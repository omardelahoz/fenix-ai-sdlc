# ADR-0021: Embedded SQLite Persistence & Global Multi-Project Registry

- **Status:** Proposed (Ready for Implementation)
- **Date:** 2026-12-26
- **Related:** ADR-0018 (Auth/Subscriptions), ADR-0019 (Web Dashboard), ADR-0020 (Engineering Governance)

## Context

Fénix AI SDLC currently stores operational UI state (natural-language requests, execution history, and approval decisions) in flat JSON files scoped to a single workspace directory (`_fenix/*.json`), and `fenix ui --dir <path>` manages only one workspace at a time.

In real daily usage, a user installs Fénix once on their machine and wants to govern **multiple independent projects across arbitrary directories and drives** (for example, `C:\proyectos\dh` and `D:\pro\info`) from a single Mission Control instance, with reliable concurrency, queryable history, KPIs, and auditable gate decisions.

## Decision

### 1. Storage Engine: Pure-Go Embedded SQLite (`~/.fenix/fenix.db`)
- Adopt **SQLite** via **`modernc.org/sqlite`** over Go's standard `database/sql` interface.
- **Why pure-Go SQLite:**
  - Zero external server installation or configuration for end users.
  - Zero CGO / C compiler (`gcc`) requirement on Windows, macOS, or Linux.
  - ACID transactions and safe concurrent CLI + Web Dashboard access via **WAL mode** (`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;`).
  - Clean `Repository` abstraction over `database/sql` so enterprise server deployments can swap SQLite for **PostgreSQL** with minimal adapter changes.
- Default database path: `<UserHome>/.fenix/fenix.db` (overridable via `FENIX_DB_PATH` or `--db` for isolated testing and CI).

### 2. Clear Boundary: SQLite vs. Git-Tracked Filesystem
| Stored in SQLite (`~/.fenix/fenix.db`) | Stored in Project Folder (Git-friendly) |
|---|---|
| Global multi-project registry (`id`, `name`, `root_path`) | `.fdl`, `.wdl`, `.pmf` specifications |
| Natural-language requests (`FEAT-xxx`, `BUG-xxx`, status, priority) | Project-level agent overrides (`.fenix/agents/`) |
| Execution runs & metrics (duration, stage counts, policy SHA-256) | Project-level policy overrides (`.fenix/policies/`) |
| Traceable human gate approval audit trail | Stage deliverables (`_fenix/artifacts/*.md`) |
| Workspace/dashboard preferences (`settings`) | Generated source code (`_fenix/generated/`) |

Each registered project keeps its own isolated artifacts, generated code, agents, and policies inside its own `root_path`.

### 3. Relational Schema (v1)

```sql
CREATE TABLE IF NOT EXISTS schema_migrations (
  version     INTEGER PRIMARY KEY,
  applied_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
  id               TEXT PRIMARY KEY,
  name             TEXT NOT NULL,
  root_path        TEXT NOT NULL UNIQUE,
  description      TEXT DEFAULT '',
  default_provider TEXT DEFAULT '',
  created_at       TEXT NOT NULL,
  updated_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS requests (
  id           TEXT PRIMARY KEY,
  project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  fdl_path     TEXT NOT NULL,
  type         TEXT NOT NULL, -- feature | bug | improvement | refactor
  title        TEXT NOT NULL,
  description  TEXT DEFAULT '',
  priority     TEXT NOT NULL, -- low | medium | high
  event_name   TEXT NOT NULL,
  status       TEXT NOT NULL, -- pending | running | awaiting_approval | completed | failed | rejected
  created_at   TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS executions (
  run_id              TEXT PRIMARY KEY,
  project_id          TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  request_id          TEXT DEFAULT '',
  provider            TEXT NOT NULL,
  status              TEXT NOT NULL,
  stages_total        INTEGER DEFAULT 0,
  stages_completed    INTEGER DEFAULT 0,
  generated_dir       TEXT DEFAULT '',
  generated_count     INTEGER DEFAULT 0,
  policy_manifest_sha TEXT DEFAULT '',
  started_at          TEXT NOT NULL,
  completed_at        TEXT NOT NULL,
  duration            TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS approvals (
  id          TEXT PRIMARY KEY,
  project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  request_id  TEXT DEFAULT '',
  run_id      TEXT DEFAULT '',
  stage_name  TEXT NOT NULL,
  decision    TEXT NOT NULL, -- approve | request_changes | reject
  actor       TEXT NOT NULL,
  comment     TEXT DEFAULT '',
  timestamp   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
```

### 4. Multi-Project APIs & CLI Contracts
- **REST APIs (`core/pkg/ui`):**
  - `GET /api/projects` — list all registered projects across any drive/directory with live status & progress.
  - `POST /api/projects` — register an existing folder (`root_path`) or scaffold a new project (`create: true`) in any chosen directory.
  - `DELETE /api/projects?id=<id>` — unregister a project from the catalog (never deletes files from disk).
  - `POST /api/projects/select` — switch the active workspace context in the dashboard.
- **CLI (`cmd/fenix`):**
  - `fenix projects list` — list all registered projects and their paths.
  - `fenix projects add <path> [--name <name>]` — register an existing folder.
  - `fenix projects remove <id>` — unregister from the global catalog.
  - `fenix new <path>` — automatically registers the newly scaffolded project in `~/.fenix/fenix.db`.

### 5. Security & Path Safety
- Validate that `root_path` exists (or its parent exists when creating a new project), normalize with `filepath.Clean` + `filepath.Abs`, and reject invalid/empty paths.
- Unregistering a project only removes its metadata row from SQLite; it **never** deletes source files on disk.
- Automatic one-time migration imports any legacy `_fenix/requests.json`, `history.json`, and `approvals.json` if present.

## Implementation Plan
1. Add `modernc.org/sqlite` to `core/go.mod` and create `core/pkg/storage/` (`db.go`, `migrations.go`, `repository.go`, `storage_test.go`).
2. Wire `core/pkg/storage` into `core/pkg/ui/server.go` (replacing flat JSON persistence) and add `/api/projects` endpoints.
3. Update `core/pkg/ui/static/index.html` *Proyectos* screen with **"+ Registrar carpeta existente"**, **"+ Crear proyecto nuevo"**, and one-click project switching.
4. Add `fenix projects` subcommand and auto-registration inside `fenix new` in `cmd/fenix/main.go`.
5. Run full regression tests (`go test ./...`) using isolated temp SQLite files (`t.TempDir()`).
