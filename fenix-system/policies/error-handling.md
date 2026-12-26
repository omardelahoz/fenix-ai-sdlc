# Error Handling

Policy ID: error-handling  
Version: 1.0.0  
Applicability: application and integration contributors.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### ERR-01 - Explicit failure semantics

**Requirement:** Distinguish validation, absent resource, forbidden access, conflict, cancellation, timeout and infrastructure failure using approved contract. Preserve business invariants and avoid false success.

**Evidence:** Tests for changed error paths and expected status/envelope.

### ERR-02 - Central consistent mapping

**Requirement:** Reuse approved error middleware/patterns. No stack traces, SQL, internal paths, secrets or sensitive context in public errors. Preserve correlation IDs where approved.

**Evidence:** Inspect safe responses and docs.

### ERR-03 - Exception hygiene

**Requirement:** Catch only where recovery, translation or cleanup is possible. Do not swallow failures or use exceptions for normal control flow unnecessarily. Preserve causal chains in authorized diagnostics.

**Evidence:** Negative tests and review of exception boundaries.

### ERR-04 - Timeout, retries and cancellation

**Requirement:** Use bounded timeout and retry budgets; retry only transient, safe/idempotent operations using approved policy. Propagate cancellation and clean up. Avoid retry storms and duplicate writes.

**Evidence:** Failure, retry, cancellation and cleanup tests.

### ERR-05 - Partial failure and recovery

**Requirement:** Respect transactional boundaries and approved compensating/recovery/outbox patterns. Do not pretend cross-system success; escalate missing guarantees.

**Evidence:** Partial failure and recovery evidence when applicable.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
