# Architecture Governance

Policy ID: architecture-governance  
Version: 1.0.0  
Applicability: architects and engineering/review contributors.

## Normative controls

Apply each relevant MUST control; record applicability, actual evidence and outcome using QG-06. Do not treat an absent required check as a pass. Escalate conflicting approved requirements.

### ARCH-01 - Boundaries and responsibility

**Requirement:** Map approved requirements/NFRs to cohesive components, ownership, dependency direction, data boundaries and trust boundaries. Favor existing architecture and simplest solution; no speculative distributed design.

**Evidence:** Component and data-flow references; traceability.

### ARCH-02 - Decision records and tradeoffs

**Requirement:** Record context, alternatives, decision, consequences, constraints, owner and status. Distinguish proposed ADR from approved; do not silently supersede prior decisions.

**Evidence:** ADRs with links and explicit approval status.

### ARCH-03 - Contracts and compatibility

**Requirement:** Specify concrete protocols, requests/responses, schemas, versions, authentication/authorization, errors, event semantics and consistency. Evaluate consumer compatibility and evolution strategy.

**Evidence:** Versioned API/event contracts and dependency mapping.

### ARCH-04 - Security and resilience

**Requirement:** Threat model entry points, identity, data ownership and abuse paths; define safe error, timeout, cancellation, retry, idempotency and operational patterns aligned with SEC/API/DB/ERR/PERF/OBS.

**Evidence:** Security model, relevant failure flows and constraints.

### ARCH-05 - Capacity, cost and change

**Requirement:** Tie technology choices, capacity, latency, reliability and cost to verified constraints or documented assumptions awaiting approval. Avoid unmeasured guarantees. Plan incremental rollout, migration and operational readiness.

**Evidence:** Tradeoff and measurable NFR traceability; explicit unknowns.

### ARCH-06 - Handoff integrity

**Requirement:** Produce implementable blueprint/diagrams and contracts with consistent terminology and no unresolved blocking decisions. Human architecture approval remains separate.

**Evidence:** Blueprint consistency and review-readiness evidence.

