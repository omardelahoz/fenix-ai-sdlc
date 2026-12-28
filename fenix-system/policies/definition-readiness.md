# Definition Readiness

Policy ID: definition-readiness  
Version: 1.0.0  
Applicability: product, architecture, and governance.

## Normative controls

Apply each relevant MUST control during ideation, discovery, and requirements maturation before architecture or implementation begins. Record measurable readiness evidence and enforce independent review. No authoring agent may self-approve its own definition artifacts.

### DEF-01 - Problem, objective and target actors

**Requirement:** State the business problem, measurable success objective, and all target user roles/actors without critical ambiguity.

**Evidence:** Documented vision, objectives, and actor responsibilities in `docs/product-requirements.md` or `PROJECT_SPEC.md`.

### DEF-02 - Explicit IN and OUT scope

**Requirement:** Explicitly separate what is IN scope for the current delivery from what is OUT of scope to prevent hidden assumptions and scope creep.

**Evidence:** Explicit In-Scope and Out-of-Scope sections in the requirements documentation.

### DEF-03 - Business rules and edge cases

**Requirement:** Document core business rules, domain invariants, validation rules, error paths, and edge cases; never invent unconfirmed rules.

**Evidence:** Numbered business rules and failure/edge-case scenarios documented and confirmed with the user.

### DEF-04 - Verifiable acceptance criteria

**Requirement:** Express user stories and functional requirements with observable, testable acceptance criteria (e.g., Given/When/Then).

**Evidence:** Backlog stories in `docs/backlog-epics-stories.md` or `docs/product-requirements.md` containing concrete Given/When/Then or verifiable pass/fail criteria.

### DEF-05 - Non-functional requirements and integrations

**Requirement:** Document applicable non-functional requirements (security, authentication/authorization, data retention, performance/latency, availability) and external integrations.

**Evidence:** NFR and integration sections with explicit decisions or approved defaults.

### DEF-06 - Technical constraints and environment readiness

**Requirement:** Record confirmed technology stack, target platforms (Web/Mobile/API/Desktop), database expectations, and known host/environment constraints without silently assuming unapproved technologies.

**Evidence:** Confirmed stack and environment decisions aligned with user input and Environment Preflight.

### DEF-07 - Zero unresolved critical gaps

**Requirement:** Resolve all CRITICAL open questions, missing referenced inputs, and contradictions before advancing to Architecture. Any accepted open risk must be explicitly signed off by the human stakeholder.

**Evidence:** Zero open CRITICAL gaps in the readiness assessment, or an explicit recorded human override.

### DEF-08 - Independent definition review (Separation of duties)

**Requirement:** The agent that authored the definition documentation (`product-analyst`) MUST NOT declare the definition complete on its own. An independent reviewer (`solution-architect` or designated auditor) combined with deterministic readiness scoring must verify compliance against the active Rigor Track threshold (`Light >= 65%`, `Standard >= 80%`, `Deep >= 90%`) before requesting human approval.

**Evidence:** Independent reviewer verdict (`PASS`/`FAIL`), readiness score, and gap list recorded prior to the Human Approval Gate.
