# ADR 0025: Adaptive Rigor & Iterative Definition Readiness Governance

## Status
Accepted (Implementation Roadmap — Blocks A & B)

## Context
Early ideation and product definition are the highest-leverage phases in software engineering. However, two opposite failure modes break AI-driven SDLC platforms:
1. **Shallow one-shot discovery:** asking a fixed set of 5 canned questions (or none at all) and rushing straight into architecture and code with an immature specification, causing expensive downstream rework.
2. **Rigid one-size-fits-all ceremony:** forcing a small bugfix through the same heavy discovery ceremony as a high-risk Greenfield product.
3. **Self-approval bias:** allowing the same agent (`product-analyst`) that authored the requirements documentation to declare its own work "complete" without independent scrutiny.

## Decision

### 1. Adaptive Rigor Classification (`Light` / `Standard` / `Deep`)
Before starting definition work, `core/pkg/readiness.ClassifyRigor` evaluates initiative complexity and risk (Greenfield vs. Brownfield, request type, security/payments/external integrations, multi-platform scope) and assigns a **Rigor Track**:

| Track | Typical Scope | Readiness Threshold | Critical Gaps Allowed | Maturity Rounds |
|---|---|---:|---:|---|
| **Light** | Bugfix, minor refactor, small tweak in existing repo | **≥ 65%** | **0** | Open (user may approve at any time) |
| **Standard** | New feature or module in an existing repo | **≥ 80%** | **0** | Open (user may approve at any time) |
| **Deep** | New Greenfield product, high-risk domain (payments/auth/compliance), multi-platform | **≥ 90%** | **0** | Open (user may approve at any time) |

### 2. Iterative Definition Maturity Loop (Open Rounds + Human Override)
Instead of a fixed questionnaire, the definition phase operates as a dynamic loop:
1. **Analyze current knowledge** (`PROJECT_SPEC.md`, existing repo files, previous answers).
2. **Identify gaps & newly surfaced unknowns** (each user answer is analyzed to see what new questions or edge cases it uncovered).
3. **Ask, research & propose concrete alternatives** (`ask_user` with options and trade-offs, never vague open-ended interrogation).
4. **Update living documentation** (`docs/product-requirements.md`, `docs/backlog-epics-stories.md`).
5. **Evaluate readiness independently** (see §3).
   - If **NOT sufficient**: loop back to step 2 with the exact gap list.
   - If **sufficient**: trigger the **Human Approval Gate** (`Solicitar aprobación`) before Architecture begins.
- **Human Override ("Ya es suficiente"):** rounds are intentionally **open** (no arbitrary round cap that stops maturing a complex product prematurely), while the user can explicitly choose **"Ya es suficiente — aprobar e iniciar con lo definido"** at any round, recording the accepted open risks in the audit log.

### 3. Policy #18 (`definition-readiness.md`) & Mandatory Separation of Duties
A new centralized, SHA-256 verified policy (`fenix-system/policies/definition-readiness.md`) defines 8 measurable controls (`DEF-01` through `DEF-08`), including **DEF-08 (Independent Review)**:
- The author agent (`product-analyst`) **MUST NOT** self-approve its own definition artifacts.
- An **independent reviewer** (`solution-architect` acting as Definition Auditor) plus the deterministic Go assessor (`core/pkg/readiness.EvaluateDefinitionDocs`) evaluate the documents against `DEF-01`..`DEF-08` and emit a structured `ReadinessReport` (`Score`, `Controls`, `Gaps`, `ReviewerVerdict`).

## Consequences
- **Positive:** Prevents premature architecture/coding on vague ideas, eliminates self-approval bias, and adapts ceremony to actual project risk.
- **Negative:** Adds an independent review step before Architecture on Standard/Deep tracks; mitigated by keeping Light tracks lean and allowing explicit human override at any round.
