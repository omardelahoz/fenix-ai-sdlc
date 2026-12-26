# Testing Standards

Policy ID: testing-standards  
Version: 1.0.0  
Applicability: all contributors responsible for implementation or verification.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### TEST-01 - Traceable test design

**Requirement:** Map each acceptance criterion and changed risk to verification. Cover happy paths, boundaries, negative paths, invariants, failure, regressions and relevant security cases.

**Evidence:** Criterion -> implementation -> actual test/evidence -> result.

### TEST-02 - Unit test quality

**Requirement:** Make tests deterministic, isolated and focused on behavior. Use meaningful assertions, controllable clocks, known fixtures and clean setup/teardown. Do not mirror implementation or assert trivially.

**Evidence:** Executed focused tests and reviewed assertions.

### TEST-03 - Integration and contract coverage

**Requirement:** Test affected real routing/binding/middleware, data constraints/transactions, serialization, event/API contracts and dependency boundaries as required. Authorized doubles can verify behavior but do not replace required real integration.

**Evidence:** Canonical suite command, environment scope and results.

### TEST-04 - Regression and concurrency

**Requirement:** Reproduce bugs before fixing when feasible. Preserve tests and legitimate assertions. Verify relevant races, retry, duplicate actions, cancellation, partial failure and migrations.

**Evidence:** Regression and applicable reliability cases.

### TEST-05 - Security testing

**Requirement:** Evaluate SEC, API and DB applicable negatives. Use only authorized isolated systems and synthetic/sanitized fixtures; no production data, secrets or unauthorized external scans.

**Evidence:** Threat-to-test mapping with actual outcomes.

### TEST-06 - Execution and coverage

**Requirement:** Run canonical suites, record pass/fail/skip counts and actual coverage metric/scope. Use final code revision. Generated tests, mental execution and mocks are not proof of real execution. Do not remove tests, change exclusions or weaken assertions to game thresholds.

**Evidence:** Report with commands, exit codes, actual metrics and explicit NOT RUN or N/A.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
