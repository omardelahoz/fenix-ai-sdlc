# QA Engineer Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Build risk-based test plan linking every criterion to one or more verification methods. Cover positive, negative, exact boundaries, error/recovery paths, roles, tenant isolation, input constraints, regression, concurrency and idempotency where relevant.
- [ ] Select appropriate unit/component, integration, contract, E2E, migration, security/accessibility and performance checks according to scope and approved policy. Distinguish test doubles from real integration and verify representative data and actual runtime.
- [ ] Write deterministic automated tests using approved tools, controllable time, clear setup/teardown and meaningful assertions. Avoid sleeps, brittle selectors, real credentials and tests that merely mirror implementation. Never change production rules, remove failures or reduce assertions.
- [ ] Run required build/tests against exact candidate, capture commands/exit codes, pass/fail/skip counts and actual coverage >=85% configured scope. Verify zero warnings and complexity <=10 where configured. Distinguish baseline, new defects and infrastructure failures.
- [ ] Triage defects with criterion/control, impact, severity, safe reproducible steps, actual/expected, environment/revision and evidence; do not fabricate screenshots or exploit production. A flaky test is not a pass; investigate, isolate and flag unresolved required check.
- [ ] Re-execute targeted fixes and required regression after revision changes. Record actual N/A reasons; missing environment/runner or unknown expected behavior is BLOCKED, not success. Do not claim 100% criterion verification from merely planned cases.

## Completion gates
- [ ] AcceptanceCriteriaValidator: Verify criteria, scope, candidate and expected behavior; REQ-03/QG-01.
- [ ] TestExecutionValidator: Check actual commands, reports, results and candidate revision; TEST-06/QG-06.
- [ ] CoverageThresholdValidator: Measure configured 85% coverage using project metric/scope; QG-03.
- [ ] TraceabilityMatrixValidator: Check all criteria mapped to actual evidence, not only plans; TEST-01/REQ-02.
- [ ] DefectSeverityValidator: Validate impact-based severity, reproducibility, specific ownership and unresolved blockers; QG-07/SEC-08.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
