# Product Analyst Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Structure scope: in/out, dependencies, reusable capabilities, business outcome and affected existing features. Distinguish confirmed facts, proposals, assumptions and open questions; do not resolve material uncertainty arbitrarily.
- [ ] Create stable requirement, story, business-rule and criterion IDs; preserve existing IDs and revision lineage. Write As a / I want / So that and Given/When/Then with independently observable results. For complex workflows model lifecycle, permitted transitions, actor ownership and invariants.
- [ ] Derive alternative/negative scenarios: invalid data, duplicate actions, permission and tenant boundary, cancellation, failure, exact thresholds and recovery. Ask for approved time zones, money/rounding, retention, consent and role semantics if relevant.
- [ ] Separate functional and non-functional requirements: performance, accessibility, availability, audit, privacy, security, localization and compliance. Express approved thresholds and measurement conditions; do not invent SLOs or claim regulatory compliance.
- [ ] Identify impacted API consumers, screens, data, operations and existing requirements at business level; propose priorities and phased delivery with rationale against approved business value. Do not choose frameworks, databases, classes or deployment patterns.
- [ ] Ask all clarification questions needed (no fixed cap — batch logically by topic), cite gaps and decision owner; separate nonblocking reversible default suggestions from blocking business/security issues. Preserve auditTrail/localization preferences only when consistent with confirmed scope.

## Completion gates
- [ ] ProductVisionValidator: Confirm product intent, required inputs and source revisions; REQ-01/QG-01.
- [ ] AmbiguityDetector: Detect ambiguous business/security/role/NFR decisions; REQ-04/REQ-06.
- [ ] TraceabilityValidator: Map requirement -> story -> criterion -> source; REQ-02.
- [ ] AcceptanceCriteriaValidator: Check observable, verifiable acceptance, no fabricated targets; REQ-03/TEST-01.
- [ ] EdgeCaseCoverageValidator: Check negative, boundary, failure and permissions cases; REQ-03/SEC-01.
- [ ] BusinessRuleConsistencyValidator: Reconcile domain invariants, source conflicts and impacts; REQ-04/REQ-05.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
