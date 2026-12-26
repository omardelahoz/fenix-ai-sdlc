# Database Security and Integrity

Policy ID: database-security  
Version: 1.0.0  
Applicability: persistence contributors, architects, QA and review.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### DB-01 - Authorized access and isolation

**Requirement:** Use approved least-privilege data-access identity. Scope queries and mutations by authorized tenant/ownership at the relevant data boundary; do not trust caller ownership.

**Evidence:** Cross-tenant negative tests and access review.

### DB-02 - Injection and dynamic queries

**Requirement:** Parameterize SQL/NoSQL queries and operations. Allowlist dynamic identifiers or filters when required. Never concatenate untrusted expressions or execute user-provided queries.

**Evidence:** Safe special-character tests and query review.

### DB-03 - Integrity and domain constraints

**Requirement:** Respect approved unique/foreign-key/check constraints, types, precision and nullability. Preserve domain invariants across alternate paths. Do not infer missing business semantics.

**Evidence:** Constraint and boundary tests.

### DB-04 - Transactions and concurrency

**Requirement:** Keep related writes atomic; use approved isolation, concurrency tokens or atomic updates. Handle races and conflicts explicitly. Cross-system consistency requires an approved mechanism (e.g. outbox if already authorized).

**Evidence:** Concurrency, rollback and duplicate-side-effect cases where applicable.

### DB-05 - Query and resource efficiency

**Requirement:** Use bounded queries, stable ordering, selective projection, appropriate indexes and approved query shapes. Avoid N+1, unbounded scans/materialization and excessive round trips. Coordinate PERF.

**Evidence:** Query plan/representative performance evidence when required.

### DB-06 - Migrations and recovery

**Requirement:** Only approved schema/data changes; assess compatibility, locks, backfills, rollout order and approved rollback or forward recovery. Verify on isolated test DB, inspect migration artifact and coordinate database owner.

**Evidence:** Migration test/report and recovery plan. Never apply to shared/production by default.

### DB-07 - Data lifecycle, backup and privacy

**Requirement:** Use synthetic fixtures; never export production records or secrets. Respect authorized retention, deletion, backup/recovery and data classification. Escalate undefined destructive operations.

**Evidence:** Approved policy references and sanitized evidence.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
