# Quality Gates and Evidence

Policy ID: quality-gates  
Version: 1.0.0  
Applicability: all agents producing or evaluating engineering deliverables.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### QG-01 - Readiness and approval

**Requirement:** Verify approved story, acceptance criteria, architecture and standards; required policies must be resolved and loaded before implementation. Missing decisions or required policy/check capabilities block affected execution.

**Evidence:** Context and policy version/hash records.

### QG-02 - Configured build gate

**Requirement:** Execute canonical build/compile/type-check equivalent according to stack. Require success and configured diagnostic thresholds. For backend-developer v1.2.0 preserve existing compile required and zero warnings. Baseline failures are still actual failures.

**Evidence:** Command, scope, actual exit code, errors/warnings.

### QG-03 - Configured test and coverage gates

**Requirement:** Execute relevant mandatory tests and regression suites. Report actual counts and approved coverage metric/scope. Backend manifest minimum coverage remains 90%; do not silently apply backend threshold to all roles or change it.

**Evidence:** Reports, metric/scope, final revision and criterion mapping.

### QG-04 - Complexity and standards

**Requirement:** Run approved lint/static analysis and complexity check when required. Backend manifest max cyclomatic remains 10; no gaming, suppression or invented values. Other agents use their approved policy/manifest thresholds.

**Evidence:** Actual analyzer report and principled diff review.

### QG-05 - Security and compatibility

**Requirement:** Applicable blocking SEC/API/DB risks must be resolved and required evidence present. Verify public contract, schema and operational compatibility with approved baseline. Document risks and exceptions; no self-waivers.

**Evidence:** Threat matrix, relevant tests/scans, contract/migration comparison.

### QG-06 - Evidence semantics

**Requirement:** PASS = actually checked and met; FAIL = checked and violated; NOT RUN = absent/stale/invalid execution; N/A = irrelevant with specific rationale. Mandatory applicable FAIL or NOT RUN blocks success. Record baseline failures distinctly, never relabel.

**Evidence:** Per-check scope, tool/command, actual outcome, evidence reference, applicability, revision.

### QG-07 - Final gate and independent review

**Requirement:** Check required artifacts, all criteria and final revision; do not claim independent review, deployment or production certification. READY FOR REVIEW only after required gates pass; otherwise report blocker or observed failure and next owner. Labels are semantic; map to host schema.

**Evidence:** Final evidence matrix, diff, unresolved risks and handoff; enforce transition outside model.

### QG-08 - Governance and exceptions

**Requirement:** Only authorized workflow may approve a permitted exception; never waive hard constraints, security authorization or truthful evidence. Record approver, scope, reason, expiry and compensating controls when policy permits.

**Evidence:** Versioned exception reference; no implicit gate bypass.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
