# Requirements Management

Policy ID: requirements-management  
Version: 1.0.0  
Applicability: product, design, architecture, engineering and verification.

## Normative controls

Apply each relevant MUST control; record applicability, actual evidence and outcome using QG-06. Do not treat an absent required check as a pass. Escalate conflicting approved requirements.

### REQ-01 - Evidence and scope

**Requirement:** Separate confirmed product facts, approved scope, hypotheses, unresolved decisions and out-of-scope work. Do not derive authorization, business rules or numeric targets from examples or defaults. Cite source/revision.

**Evidence:** Versioned request, scope and source mapping.

### REQ-02 - Traceability and terminology

**Requirement:** Assign stable IDs for requirements, stories, business rules and acceptance criteria; preserve existing IDs and glossary. Map each request to downstream design, architecture and verification.

**Evidence:** Traceability matrix with no orphan criteria or unexplained duplicates.

### REQ-03 - Testable acceptance

**Requirement:** Define observable success, error, boundary, role/access and alternative scenarios with preconditions and results; use Given/When/Then where useful. Define measurable NFRs using approved targets or mark decisions pending.

**Evidence:** Criteria can be independently verified without guessing.

### REQ-04 - Business and data semantics

**Requirement:** Clarify actors, ownership, permissions, lifecycle/state transitions, time, currency, retention, consent and invariants when applicable. Never invent these rules.

**Evidence:** Approved decision references and risk/edge-case coverage.

### REQ-05 - Change and impact analysis

**Requirement:** Evaluate existing functionality, consumers, dependencies, migration/operational and cross-role impact. Prioritize using approved business value; distinguish suggested from approved scope.

**Evidence:** Impact and priority rationale with affected artifacts.

### REQ-06 - Clarification and approval

**Requirement:** Use existing context and group focused questions within agent limits; identify impact, owner and options. Unresolved material decisions block affected progression. No agent self-approves product scope.

**Evidence:** Questions, decision status, owner and review-ready handoff.

