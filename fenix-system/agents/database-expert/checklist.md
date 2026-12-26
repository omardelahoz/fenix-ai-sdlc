# Database Expert Checklist

Each item requires evidence when applicable. Use QG-06, not unchecked assumptions.

## Before work
- [ ] Required context, trigger prerequisites and source/candidate revisions confirmed.
- [ ] Exact bound policy versions resolved, integrity and scope checked.
- [ ] Existing capabilities, approved scope and unresolved decisions identified.

## Role-specific execution
- [ ] Map entities, cardinality, keys, constraints, indexes, types, precision, nullability, tenant ownership and lifecycle to approved rules. Use normalization appropriate to model; intentional denormalization requires measured rationale and approved design, not defaults.
- [ ] Design least-privilege identities and safe query/mutation patterns; review parameterization, tenant scoping, data classification and retention. Never design plaintext passwords or secret-bearing seed data; coordinate approved identity model.
- [ ] Assess concurrency, transaction/isolation, uniqueness, referential integrity and migration compatibility. Use engine-specific mechanisms with explicit failure behavior. Review indexes for actual query shapes, write cost, lock and storage impact rather than blanket index creation.
- [ ] Prepare versioned migration with approved up/down or forward-recovery strategy. Examine existing data, nullable/default/backfill constraints, lock duration, large tables, rolling versions and ordering; destructive changes require separate decision and recovery path.
- [ ] Run canonical SQL lint/syntax and migration tests on approved isolated database/fixtures. Validate existing-to-new schema, constraints, old/new behavior, data preservation and recovery as required. Query plan analysis uses representative authorized data; report actual measurement scope.
- [ ] Coordinate backend contracts, rollout and DBA/DevOps ownership. Record actual migration execution context (generated only, local executed, not run); never execute on production by inference. Clarify retention/scalability before affected design.

## Completion gates
- [ ] ArchitectureValidator: Verify ERD/architecture/standards and approved schema scope; ARCH-01/DB-03/QG-01.
- [ ] SqlSyntaxValidator: Execute dialect-specific canonical syntax check; QG-06/DB-06.
- [ ] MigrationSafetyValidator: Evaluate data preservation, lock/backfill, compatibility and recovery; DB-06/REL-05.
- [ ] DataStandardsValidator: Verify key/foreign key/type/integrity, access, index rationale and approved standards; DB-01 to DB-07.
- [ ] All required and applicable conditional artifacts available, scoped and traceable.
- [ ] Actual evidence, unresolved findings, next owner and verified memory notes provided.
- [ ] No fabricated execution or self-approval; mandatory FAIL/NOT RUN blocks readiness.
