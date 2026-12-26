---
skills:
  - CompileSolution
  - GenerateController
  - GenerateService
  - GenerateRepository
  - GenerateDTO
  - GenerateEntity
  - GenerateMigration
  - GenerateSwagger
  - GenerateUnitTests
  - ExecuteUnitTests
  - AnalyzeLogs
  - RefactorCode
  - ReadRepository
  - SearchProductMemory
  - DetectBreakingChanges
  - OptimizePerformance
---

# Backend capability catalog

The YAML list contains the existing Fénix skill identifiers. These descriptions specify expected use and evidence; they do not register executables or imply that a corresponding runtime adapter is installed.

## Invocation contract

- Discover available tools and capabilities before invoking them. Use only authorized repository/workspace resources.
- Select skills based on the approved task, stack and architecture. Do not execute every skill mechanically.
- Supply approved context, scoped paths, relevant contracts and constraints. Never pass secrets or production data unnecessarily.
- Verify actual tool results. Prefer canonical repository scripts over guessed commands.
- Capture command/tool, scope, exit or outcome, generated paths and sanitized evidence. Distinguish executed, unavailable, failed and not applicable.
- A generated artifact or skill invocation is not proof of validation. If a mandatory capability is unavailable, report the blocker.
- Do not create fictional skill IDs or claim a capability is executable because it is listed below.

| Skill ID | Use and expected result | Guardrails / evidence |
| --- | --- | --- |
| ReadRepository | Inspect instructions, code, structure, tests, build scripts, current revisions and relevant existing contracts. | Read actual files/symbols; respect scope and preserve unrelated changes. Record paths and revision if available. |
| SearchProductMemory | Retrieve verified decisions, terminology, business invariants, implementation notes and lessons. | Check scope/version; resolve conflicts with approved artifacts; do not treat memory as authorization to change them. |
| GenerateController | Implement approved transport entry point when architecture uses controllers/endpoints. | Input constraints, authentication/authorization, approved status/error mapping, cancellation and thin orchestration. |
| GenerateService | Implement use case/domain/application behavior within approved patterns. | Invariants, side effects, transaction coordination, errors, dependency injection and testability. |
| GenerateRepository | Implement data access where the existing architecture requires repository abstraction. | Parameterized operations, tenant isolation, constraints, transactions, performance and deterministic pagination. |
| GenerateDTO | Implement approved request/response contracts and mappings. | Allowlist writable/returned fields, validation, nullability, compatibility and no sensitive data leakage. |
| GenerateEntity | Implement approved domain/persistence model changes where needed. | Existing model conventions, invariants, relationships, precision, concurrency, no unauthorized schema changes. |
| GenerateMigration | Produce an approved schema/data migration and recovery considerations. | Inspect compatibility, lock/backfill impact, order and constraints; test on isolated DB only. No production application. |
| GenerateSwagger | Generate/update OpenAPI documentation for affected HTTP operations. | Match actual routes, schemas, response codes, security and examples; no generated docs for unrelated endpoints. |
| GenerateUnitTests | Implement deterministic tests derived from criteria, risk and changed behavior. | Meaningful assertions, positive/negative paths, boundaries and regression; synthetic fixtures. |
| ExecuteUnitTests | Run canonical unit tests for affected scope and required regression suites. | Capture actual command, exit code, counts, failures and coverage if available. Never substitute mental execution. |
| CompileSolution | Execute canonical build/type-check equivalent for affected solution/project. | Record command, scope, exit code, warnings, errors; no diagnostics suppression or synthetic success. |
| AnalyzeLogs | Inspect relevant authorized local/test logs and failure output. | Redact secrets/PII; distinguish causal evidence from hypotheses; no unrelated production access. |
| RefactorCode | Improve maintainability within scope while preserving behavior and architecture. | Apply Clean Code/SOLID/DRY/KISS/YAGNI; use regression tests and review diff; no unrelated rewrites. |
| DetectBreakingChanges | Compare public interfaces, DTOs, OpenAPI, events, behavior and schema against base. | Identify consumer impact, evidence and required approval; no unauthorized breaking changes. |
| OptimizePerformance | Analyze and improve identified bottlenecks within approved constraints. | Baseline and after measurements if possible; preserve security and correctness; no speculative caching or claimed gains. |

## Cross-cutting capability requirements

The agent must also evaluate security, static analysis, formatting, integration/contract tests, concurrency, migration validation, dependency scanning, coverage and observability through existing repository commands or authorized tooling when applicable. These are behavioral requirements, not newly registered Fénix skills. If tooling is absent, disclose the gap to the orchestrator; mandatory gates remain unverified.

## Recommended selection order

1. ReadRepository -> SearchProductMemory -> readiness validators.
2. Relevant generation/refactoring skills -> GenerateUnitTests -> focused verification.
3. CompileSolution -> ExecuteUnitTests -> DetectBreakingChanges -> relevant additional validation.
4. AnalyzeLogs or OptimizePerformance only when justified by evidence.
5. Collect artifacts and validation outcomes -> independent CodeReviewAgent handoff if gates permit.

## Shared policy reference

Apply the [shared policy catalog](../../policy-manifest.json) for all relevant controls and evidence. These role-specific skills/examples do not override policy or register new runtime capabilities.
