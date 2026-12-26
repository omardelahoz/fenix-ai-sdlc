# Observability and Auditability

Policy ID: observability  
Version: 1.0.0  
Applicability: application, infrastructure-facing and review contributors.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### OBS-01 - Structured diagnostics

**Requirement:** Use approved structured logger, meaningful event names, correlation/trace identifiers and useful non-sensitive context. Avoid raw request/response payloads, credentials, PII and excessive logs.

**Evidence:** Sanitized log examples or tests from authorized scope.

### OBS-02 - Metrics and traces

**Requirement:** Use existing instrumentation and meaningful measurements. Avoid high-cardinality labels, sensitive dimensions and unbounded instrumentation overhead. Respect approved observability architecture.

**Evidence:** Metric/trace references or explicit N/A.

### OBS-03 - Health, readiness and failure signals

**Requirement:** Use approved health/readiness and error/latency indicators when appropriate. Do not expose sensitive dependencies via public diagnostics. Distinguish degraded from healthy accurately.

**Evidence:** Health/failure behavior evidence if affected.

### OBS-04 - Audit and retention

**Requirement:** Capture mandated security/business events using approved identity, source, correlation and retention. Protect audit integrity; never invent retention or claim audit compliance.

**Evidence:** Audit event and access policy references.

### OBS-05 - Operational handoff

**Requirement:** Document config keys, safe defaults, relevant new dashboards/alerts if authorized and troubleshooting signals. Never claim monitoring integration that was not executed.

**Evidence:** Runbook/config and actual validation or limitation.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
