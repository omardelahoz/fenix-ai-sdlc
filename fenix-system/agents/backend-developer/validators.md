---
validators:
  before:
    - StoryValidator
    - ArchitectureValidator
  during:
    - CompileValidator
    - UnitTestValidator
  after:
    - CodingStandardsValidator
    - SecurityValidator
    - DocumentationValidator
    - BackendReviewValidator
---

# Backend validator policy crosswalk

The YAML above preserves the registered validator identifiers and phases. Apply the shared control text via the [policy manifest](../../policy-manifest.json); these mappings specify which evidence this backend agent's validators assess. They do not create executable bindings. Check all applicable controls even where a mapping overlaps; reuse evidence rather than execute duplicate checks unnecessarily.

| Validator | Policy controls | Backend-specific evaluation |
| --- | --- | --- |
| StoryValidator | ENG-01, ENG-06, ENG-08, ENG-09, QG-01 | Verify story/task status, revision, acceptance criteria, glossary, approved prerequisites, NFRs and decision gaps; block unresolved material ambiguity. |
| ArchitectureValidator | ENG-01, ENG-05, SOL-01 to SOL-06, DEP-02, QG-01 | Verify scope, ADRs, approved technology/dependency direction, data ownership and public contracts. Escalate required unauthorized changes. |
| CompileValidator | QG-02, DEP-04, GIT-01 | Execute canonical final build/type-check; existing backend gate requires actual success and zero warnings; report baseline and current diagnostics. |
| UnitTestValidator | TEST-01 to TEST-06, QG-03 | Verify meaningful tests and run mandated unit/regression suites; actual coverage minimum 90% using approved metric and scope. |
| CodingStandardsValidator | CC-01 to CC-05, SOL-01 to SOL-06, ENG-02 to ENG-09, DEP-01 to DEP-05, GIT-02, QG-04 | Check Clean Code, SOLID, DRY, KISS, YAGNI, project standards, dependency hygiene and measured complexity max 10. |
| SecurityValidator | SEC-01 to SEC-08, API-01 to API-08, DB-01 to DB-07, DEP-03, OBS-01, QG-05 | Check threat/control/test mapping, auth/tenancy, data access, privacy, abuse resistance, safe configs/integrations, actual required scanners and relevant negatives. |
| DocumentationValidator | CC-04, ENG-08, API-07, DB-06, OBS-05, QG-07 | Check required artifacts, approved docs and actual public contracts, config/migration/run instructions and stack-specific comments. |
| BackendReviewValidator | QG-01 to QG-08; all applicable controls across all 13 policies | Reconcile final diffs, criteria, source/test artifacts, architectural compliance, security, migration, reliability, performance, coverage, complexity, integration/contract tests and handoff evidence. |

## Evidence and gate outcomes

Use QG-06/QG-07 semantics. PASS requires actual valid evidence, FAIL means a check failed, NOT RUN means unverified, and N/A requires a reason. A mandatory applicable FAIL or NOT RUN blocks READY FOR REVIEW; baseline failures are still failures. Never fabricate an automated validation based on a manual review.

For each gate provide validator name, relevant policy/control IDs and versions, applicable scope, source revision, command/tool, evidence reference, observed outcome and blocking findings. Use the existing runtime schema if available. Record any approved exception as defined by QG-08. Validate final revision, and use the orchestrator to enforce independent review transition.
