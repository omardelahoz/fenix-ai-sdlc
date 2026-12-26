# ADR-0020: Engineering Governance — Layered Agents, Central Policies & Executable Validators

- **Status:** Accepted & Implemented
- **Date:** 2026-12-26
- **Related:** `fenix-system/INTEGRATION.md`, `fenix-system/policy-manifest.json`, ADR-0018, ADR-0019

## Context

As Fénix AI SDLC moved from a compiler/runtime prototype to a governed multi-agent engineering platform, three architectural gaps emerged:

1. **Duplication & drift of engineering standards:** Embedding Clean Code, SOLID, OWASP security, testing, and release rules inside every agent prompt causes duplication, token bloat, and inconsistent enforcement.
2. **Unverified policy loading:** Markdown links inside `agent.md` are navigable documentation, not an enforcement mechanism; the engine must resolve, integrity-check, and deduplicate policies before invoking any LLM.
3. **LLM prose vs. real Quality Gates:** A model claiming *"tests pass; coverage 95%"* is not verifiable evidence. The orchestrator (`WDLEngine`) must run executable validators and block progression on mandatory failures or unexecuted checks.

## Decision

### 1. Nine Core SDLC Agents + 2-Layer Extensibility (`core/pkg/agents`)
- Base catalog in `fenix-system/agents/` (9 roles, v1.2.0, 6 files per agent: `agent.md`, `behavior.md`, `skills.md`, `validators.md`, `checklist.md`, `examples.md`):
  - `product-analyst`, `ui-ux-designer` (HTML/CSS, XAML, React, Flutter, SwiftUI, Compose), `solution-architect`, `backend-developer`, `frontend-developer`, `database-expert`, `qa-engineer`, `code-reviewer`, `devops-engineer`.
- **2-layer loading (`LoadLayeredAgents`):** loads `fenix-system/agents/` first and overlays `<workspace>/.fenix/agents/` so users/teams can add custom agents or override base agents without modifying the core distribution.
- **Explicit transition aliases (`CanonicalAgentID`):** deterministically maps `BackendDeveloper` → `backend-developer` and `CodeReviewAgent` → `code-reviewer` while preserving original manifest identifiers.
- **Zero-threshold semantics (`QualityConfig`):**
  - `warnings.allowed: 0` is always a strict literal threshold (`<= 0`).
  - `tests.minimumCoverage: 0` and `complexity.maxCyclomatic: 0` on non-code agents (`compile: optional`) are treated as non-applicable sentinels (`N/A`).

### 2. Centralized Policy Catalog & Go-Native `PolicyResolver` (`core/pkg/policies`)
- `fenix-system/policies/` holds **17 shared normative policies** defining **108 unique controls** (`### XX-01 - `), indexed by `fenix-system/policy-manifest.json` with exact version bindings per agent.
- `core/pkg/policies/manifest.go` migrates `validate_bundle.py` natively into Go (zero Python dependency):
  - Rejects duplicate JSON keys, path traversal, symlinks, uncataloged files, duplicate control IDs, and version mismatches.
  - Verifies **SHA-256** of canonical UTF-8 content (CRLF normalized to LF).
  - Resolves and deduplicates exact `(id, version)` bindings in deterministic manifest order with hash-keyed caching.
  - Blocks governed execution immediately if any required policy is missing or tampered.
- Exposed via CLI as **`fenix policy verify [dir]`**.

### 3. Executable Validators & Structured Evidence (`core/pkg/validators`)
- Introduces `ValidatorRunner`, `ValidationEvidence`, and semantic states: `PASS`, `FAIL`, `NOT RUN`, and `N/A` (which **requires an explicit `Reason`**).
- Built-in runners: `PolicyResolutionValidator` (`QG-06`), `DeliverableExistsValidator` (`QG-01`), `SecretsScanValidator` (`SEC-02`), and `CommandValidator` (for real `go build` / `go test` execution).
- Integrated into `WDLEngine` (`core/pkg/runtime/wdl_engine.go`): every `ProcessorExecutionRecord` records `agent_version`, `policy_manifest_sha256`, `applied_policies`, `policy_tokens_est`, and `validations`; `EvaluateGateReadiness` blocks stage transitions on any mandatory `FAIL`, `NOT RUN`, or unjustified `N/A`.

## Consequences

- **Positive:** Deterministic, auditable governance with zero Python runtime dependency; full backward compatibility for unbound/custom project agents; zero prompt duplication per execution.
- **Follow-up:** Expand `CommandValidator` bindings to run language-specific build/test/coverage suites automatically against generated code directories, and surface policy/validation evidence in the upcoming UX/UI redesign (Dashboard, Requests, Deliverables, Approvals).
