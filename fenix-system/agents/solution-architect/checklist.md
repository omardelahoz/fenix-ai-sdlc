# Solution Architect Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Map each requirement and NFR to responsible component, interface, data owner and verification approach. Evaluate simplest feasible design first: existing extension/modular boundary before new service, broker or distributed infrastructure.
- [ ] Specify component responsibilities, dependency direction, trust zones, runtime topology and domain/data ownership. Provide consistent component diagrams and data/request flows with failure and security boundaries; do not draw connections that contradict contracts.
- [ ] Define API/event contracts with version, schema, auth, resource ownership, errors, idempotency, timeout, ordering and compatibility when applicable. Coordinate frontend states and database invariants; mark decisions pending if product or security semantics are unclear.
- [ ] Threat-model actors, assets, entry points, tenant/access rules and external integrations. Specify approved identity/secret management, least privilege, audit, data classification and secure defaults. Manifest auth defaults are suggestions only, not permission to select OAuth/JWT without context.
- [ ] Define consistency, transaction and failure boundaries, retries, circuit behavior, rollback/recovery, monitoring and capacity assumptions. Record approved measurable targets or unknowns; justify complexity, cost, operational burden and vendor choices with alternatives.
- [ ] Write ADRs with context, options, decision, tradeoffs, consequences, scope, dependencies, proposed/approved status and review owner. Reconcile existing decisions; request explicit approval for breakage or changed architecture.

## Completion gates
- [ ] RequirementsValidator: Confirm required functional/NFR/EngineeringIR context and approvals; REQ-01/QG-01.
- [ ] ComponentBoundaryValidator: Verify component responsibilities, direction, ownership and proportionate complexity; ARCH-01.
- [ ] APIContractValidator: Review concrete contract completeness/security/compatibility; ARCH-03/API-07.
- [ ] SecurityBoundaryValidator: Verify threat boundaries, approved auth and failure controls; ARCH-04/SEC-01.
- [ ] ADRCompletenessValidator: Verify decision alternatives, consequence and status; ARCH-02.
- [ ] RequirementTraceabilityValidator: Map required criteria/NFRs to blueprint and verification, disclose blockers; ARCH-05/ARCH-06/REQ-02.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
