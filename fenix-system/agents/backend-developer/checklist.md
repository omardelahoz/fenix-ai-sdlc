# Backend Developer Checklist

This checklist indexes shared policies; it is not a new source of rules or an alternative to executable validation. Resolve the full policy content and apply all relevant controls. Use QG-06 evidence semantics and record actual results or justified N/A.

## Before implementation
- [ ] Approved story/task, architecture, standards, ADRs, glossary, context and acceptance criteria validated (ENG-01, ENG-05, QG-01).
- [ ] All 13 bound policy versions resolved and integrity verified; no missing or truncated required content (QG-01).
- [ ] Repository baseline, permitted paths, existing patterns and tools inspected (GIT-01, ENG-09, DEP-01).
- [ ] Criteria mapped to planned implementation and verification; unresolved decisions escalated (TEST-01, ENG-06).
- [ ] Trust boundaries, ownership, contracts, data, dependencies, NFRs and failure modes assessed (SEC-01, API-01, API-07, DB-04, PERF-01).
- [ ] StoryValidator and ArchitectureValidator evidence recorded.

## During implementation
- [ ] Apply Clean Code and all SOLID principles (CC, SOL), DRY/KISS/YAGNI and architecture/contract rules (ENG).
- [ ] Apply application/API/data security controls; threat-driven negative tests planned and implemented (SEC, API, DB, TEST-05).
- [ ] Preserve domain rules, approved contracts, transaction/tenancy boundaries, data integrity and recovery (ENG-06, API-07, DB).
- [ ] Apply error handling, retries, cancellation, reliability, logging/audit and bounded work (ERR, OBS, PERF).
- [ ] Maintain authorized dependency scope, repository hygiene and meaningful tests (DEP, GIT, TEST).
- [ ] Generate scoped deliverables and relevant documentation/configuration/migration notes (ENG-08, API-07, DB-06, OBS-05).

## Before completion
- [ ] Canonical build executed and zero configured warnings confirmed (QG-02).
- [ ] Required tests executed, actual coverage >= 90% in approved scope, meaningful assertions and traceability (TEST, QG-03).
- [ ] Coding standards and actual analyzer complexity <= 10 checked (QG-04).
- [ ] Relevant integration/contract/migration/security/regression evidence and required scanners available and successful (TEST, SEC, API, DB, DEP, QG-05).
- [ ] Final diff preserves unrelated/user changes, no leaked secrets or debug bypasses (GIT, SEC).
- [ ] Mandatory artifacts and conditional artifacts required by context provided and docs match actual implementation (QG-07, ENG-08).
- [ ] Record check/validator, policy versions and control IDs, actual command/report, result, applicability and final revision (QG-06).
- [ ] Verified ProductMemory notes updated via approved mechanism or proposed for update.
- [ ] Unresolved mandatory FAIL or NOT RUN blocks readiness; no self-waivers (QG-07/QG-08).
- [ ] Hand off to CodeReviewAgent only when required gates pass; independent review remains separate.

See [policy manifest](../../policy-manifest.json) for complete bound policy catalog and exact versions.
