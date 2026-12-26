# API Security

Policy ID: api-security  
Version: 1.0.0  
Applicability: API producers, API consumers, architects, QA and review.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### API-01 - BOLA / IDOR

**Requirement:** Enforce authenticated resource ownership and tenant scope on reads, writes, deletes, searches, and every alternate entry point. Resource identifiers alone never establish authorization. Apply approved absence/forbidden response behavior without leaking restricted existence.

**Evidence:** Principal A cannot access or enumerate principal B resources.

### API-02 - Authentication and function authorization

**Requirement:** Use approved middleware and service identities; authenticate correctly, enforce server-side permission checks per privileged operation and keep admin/internal endpoints protected. Do not bypass auth for testing.

**Evidence:** Unauthenticated, invalid credential and ordinary-user/admin negative cases.

### API-03 - Property authorization and mass assignment

**Requirement:** Allowlist writable and returned properties; use approved DTO mapping. Authority fields must derive from trusted context. Never return internal/sensitive attributes accidentally.

**Evidence:** Unexpected authority fields cannot alter privileges, restricted fields absent.

### API-04 - Input, pagination and resource control

**Requirement:** Validate request content types, identifiers, sizes, types, filters and sort keys. Bound results, payloads, concurrency, expensive operations and rate limits according to approved policy.

**Evidence:** Malformed, excessive and boundary requests handled predictably.

### API-05 - Sensitive business flows and replay

**Requirement:** Apply approved business limits, idempotency, deduplication, nonce/timestamp/signature checks and atomic state transitions where relevant. Preserve semantics across retries; do not invent a public idempotency contract.

**Evidence:** Repeat/concurrent requests and invalid/replayed callbacks do not bypass approved controls.

### API-06 - SSRF and unsafe integrations

**Requirement:** Use approved outbound destinations, clients, configuration, TLS and credentials. Validate redirects and resolved destinations where applicable; block unauthorized internal/metadata destinations. Validate external responses, timeouts, webhook signatures and errors.

**Evidence:** Unsafe destinations rejected without prohibited network call; malformed response/timeouts tested.

### API-07 - API contracts, inventory and misconfiguration

**Requirement:** Honor approved REST/GraphQL/RPC/event routes, versioning, response schemas, statuses, error envelopes, auth policies and compatibility. Document affected public operations including safe examples and access requirements; no undocumented debug/admin routes.

**Evidence:** Contract comparison and OpenAPI/docs inspection; relevant auth and error tests.

### API-08 - Security verification

**Requirement:** Use project-approved OWASP API Security Top 10 reference when available. Map each applicable API abuse risk to control and negative evidence. Coordinate SEC, ERR, DB and PERF; avoid claiming assurance when verification is absent.

**Evidence:** API threat matrix, executed relevant negative and contract tests, actual scan results when mandated.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
