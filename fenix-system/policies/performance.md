# Performance and Reliability

Policy ID: performance  
Version: 1.0.0  
Applicability: engineering, architecture, QA and review contributors.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### PERF-01 - Budget and measurement

**Requirement:** Use approved SLOs/resource targets. Establish representative baseline and compare after change where required. Never invent performance claims or set arbitrary SLOs.

**Evidence:** Comparable measurement, environment and scope; limitations.

### PERF-02 - Bounded work and data access

**Requirement:** Control payload size, pagination, concurrency, queues and expensive work per policy. Avoid N+1, excessive allocations, unnecessary round trips and blocking I/O.

**Evidence:** Representative tests or query/profile evidence.

### PERF-03 - Resilience

**Requirement:** Use approved timeout, cancellation, retry/backoff, circuit breaker and backpressure patterns proportionately. Do not retry permanent failures or create duplicate side effects. Coordinate ERR and DB.

**Evidence:** Relevant timeout, overload and retry tests.

### PERF-04 - Async messaging

**Requirement:** Preserve approved delivery semantics, ordering, correlation, deduplication, retry/dead-letter and poison-message handling. Do not introduce a messaging architecture without approval.

**Evidence:** Delivery/failure cases and contract evidence.

### PERF-05 - Caching and consistency

**Requirement:** Only introduce cache where approved and evidence supports it. Define invalidation, TTL, isolation and consistency based on approved semantics; never use cache as authorization source.

**Evidence:** Cache correctness and isolation tests when applicable.

### PERF-06 - Proportional optimization

**Requirement:** Preserve safety, correctness and readability. Use KISS/YAGNI; no speculative optimizations, unsupported capacity claims or architecture changes.

**Evidence:** Measured tradeoff or decision rationale.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
