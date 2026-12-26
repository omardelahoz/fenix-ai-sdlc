# SOLID Principles

Policy ID: solid-principles  
Version: 1.0.0  
Applicability: code and architecture contributors.

## Normative controls

MUST controls apply whenever relevant to the assigned responsibility and approved task. A truly irrelevant control may be N/A with a reason. Missing applicable mandatory evidence is not a pass; follow QG. Project-specific decisions and approved architecture govern implementation details. Escalate conflicts; do not silently weaken requirements.

### SOL-01 - SRP - Single Responsibility

**Requirement:** A component must have a coherent responsibility and reason to change. Assign transport, business policy and persistence responsibilities according to approved architecture; avoid god services and controllers that mix unrelated concerns.

**Evidence:** Responsibilities and dependencies are clear in changed modules.

### SOL-02 - OCP - Open/Closed

**Requirement:** Use existing extension points or composition for real variation; preserve existing behavior. Do not introduce speculative plugin frameworks or extension layers.

**Evidence:** Demonstrate the approved variation and regression coverage.

### SOL-03 - LSP - Liskov Substitution

**Requirement:** Implementations honor interface contracts, invariants, preconditions, postconditions, errors and observable semantics. Never substitute an implementation that violates a promised operation.

**Evidence:** Contract tests or focused tests of interchangeable implementations when relevant.

### SOL-04 - ISP - Interface Segregation

**Requirement:** Use cohesive interfaces required by consumers. Avoid broad interfaces that force unrelated dependencies, empty methods or artificial mocks.

**Evidence:** Inspect consumers and contract shape.

### SOL-05 - DIP - Dependency Inversion

**Requirement:** Respect approved dependency direction. Where architecture requires abstractions, keep high-level policies independent of infrastructure and wire concrete implementations at authorized composition roots.

**Evidence:** Architecture and dependency review; no unauthorized coupling.

### SOL-06 - Contextual application

**Requirement:** SOLID does not require an interface or class for every function. Respect functional programming, idioms and architecture. Do not reorganize unrelated code or override security for a design principle.

**Evidence:** Explain material tradeoffs and identify approved constraints.

## Review and enforcement

Check applicable controls throughout planning, implementation and review. Record control ID, applicability, outcome and evidence reference. The orchestrator must enforce applicable mandatory gates using real validators; descriptive text alone is not enforcement.
