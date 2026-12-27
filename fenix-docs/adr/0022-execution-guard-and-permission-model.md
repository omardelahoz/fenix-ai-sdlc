# ADR-0022: Execution Guard & 3-Tier Permission Model

- **Status:** Accepted & Implemented
- **Date:** 2026-12-26
- **Related:** ADR-0017 (Clarification Manager), ADR-0020 (Engineering Governance), ADR-0021 (Multi-Project SQLite)

## Context

Fénix AI SDLC aims to support end-to-end project creation and iterative development on both new (greenfield) and existing (brownfield) repositories. To achieve smooth end-to-end execution without compromising host security or repository integrity, every filesystem, shell command, Git, and backlog/board operation must pass through a deterministic, engine-enforced security boundary — never trusting LLM prose or implicit permissions.

## Decision

Introduce **`core/pkg/security.ExecutionGuard`**, a centralized 3-tier policy evaluator that returns one of three deterministic decisions before any action runs:

### Tier 1 — `DENY` (Immutable Hard Block)
Never allowed, even with human approval:
- Any file read, write, or deletion **outside the active project root directory** (`..` traversal, external absolute paths, or symlinks escaping `ProjectRoot`).
- Destructive system/repository commands (`rm -rf`, `del /s`, `format`, `Remove-Item -Recurse`, `DROP DATABASE`, `git push --force`, `git reset --hard`).
- Direct pushes to protected branches (`main` / `master`).
- Access to sensitive host credential paths (`.ssh`, `.aws`, `.kube`, `.gnupg`).

### Tier 2 — `ASK` (Requires Explicit Human Authorization)
Pauses execution and routes to the **Approvals** center with exact action details:
- **Deleting files inside the project directory** (must list exact paths to delete).
- Installing or modifying third-party dependencies (`npm install`, `go get`, `dotnet add`, `pip install`).
- Running shell/PowerShell commands outside the verified allow-list.

### Tier 3 — `ALLOW` (Automatic Within Active Project)
Permitted automatically and logged for auditability:
- Project-scoped read/inspection operations (`read`, `git status`, `git diff`, `git log`).
- Verified build, lint, and test commands (`go test`, `go build`, `go vet`, `npm test`, `npm run build`, `dotnet build`, `dotnet test`, `pytest`).
- Safe project Git operations (`clone` into authorized directory, `checkout -b fenix/...`, `add`, `commit`, `push` to `fenix/*` branches, `create-pr`).
- Backlog/Board operations (Azure DevOps / GitHub / Jira: reading/creating/updating work items, linking PRs, advancing approved stories).

## Consequences

- **Positive:** Smooth end-to-end creation and delivery with zero risk of accidental deletion outside the workspace or destructive pushes to `main`.
- **Integration:** Wired into `core/pkg/validators.CommandValidator` and `core/pkg/brownfield.ApplyChangesOnBranch`, and reusable by future Azure DevOps / GitHub / PowerShell tool adapters.
