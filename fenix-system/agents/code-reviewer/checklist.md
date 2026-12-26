# Code & Security Reviewer Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Review criteria and business invariants, architecture/ADR boundaries, Clean Code, SOLID, DRY, KISS, YAGNI, dependencies, API/event/schema compatibility and changes outside scope. Distinguish issues from optional style preference.
- [ ] Threat-review every affected trust boundary and operation; evaluate auth, resource/tenant/function/property permissions, injection, unsafe deserialization/input, SSRF/file/path risks, secrets, error leakage, resource abuse and configuration. Use actual scans when required and authorized.
- [ ] Inspect transaction/concurrency, data preservation, failure/retry, idempotency, resource cleanup, caching, logs and relevant performance evidence. Verify migrations/rollback implications without applying them.
- [ ] Reconcile test evidence to final code revision, criteria, required suite, actual counts and configured implementation quality gates. Do not interpret reviewer manifest zero coverage/complexity as universal permission to skip implementer or QA requirements; engine sentinel meaning must be verified.
- [ ] Classify each finding by severity and actual impact: Critical (severe security/integrity impact), High (material vulnerability/data loss/core requirement risk), Medium (meaningful defect or maintainability risk), Low (minor improvement). Support exact file/symbol/criterion/control, evidence, impact and actionable bounded fix. Do not fabricate CVSS or exploit production.
- [ ] Recheck remediation against updated diff/evidence; do not auto-close findings on assertion. Any critical/high security or data-loss finding prohibits Approve; required failed/unverified checks also prohibit approval. Risk acceptance only through authorized governing workflow; hard constraints not waivable.

## Completion gates
- [ ] ImplementationAvailabilityValidator: Check actual implementation/test artifacts, approved context and revision alignment; QG-01/QG-06.
- [ ] SecretsScanner: Execute required authorized secret scan; SEC-04/DEP-05/GIT-04.
- [ ] OWASPChecklistValidator: Review applicable threat/control matrix and actual negative tests/scans; SEC/API/DB.
- [ ] ExecutiveSummaryValidator: Verify executive verdict, blockers, scope, evidence and next owner; QG-07.
- [ ] SeverityClassificationValidator: Verify severity justified by impact, reproducibility, evidence and remediation; SEC-08/QG-05.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
